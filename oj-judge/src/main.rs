#[allow(dead_code)]
mod backend;
mod checker;
mod config;
mod container;
mod sandbox;

use anyhow::{Context, Result};
use backend::{BackendClient, SetFinalStatusRequest, SubmitTestcaseResultRequest};
use config::Config;
use futures_lite::StreamExt;
use lapin::{
    Connection, ConnectionProperties,
    options::{BasicAckOptions, BasicConsumeOptions, QueueDeclareOptions},
    types::FieldTable,
};
use std::env;
use tracing::{error, info, warn};
use tracing_subscriber::{layer::SubscriberExt, util::SubscriberInitExt};
use opentelemetry::trace::TracerProvider as _;
use opentelemetry_otlp::WithExportConfig;
use opentelemetry_sdk::{trace::SdkTracerProvider, Resource};
use reqwest::header::{HeaderMap, HeaderValue};
use serde::Deserialize;
use std::fs;
use std::os::unix::fs::PermissionsExt;
use std::path::PathBuf;
use uuid::Uuid;

#[derive(Deserialize, Debug)]
struct SubmissionTask {
    problem_id: Uuid,
    submission_id: Uuid,
}

fn init_tracing() -> Result<SdkTracerProvider> {
    let otel_addr = env::var("OTEL_COLLECTOR_ADDR").unwrap_or_else(|_| "http://localhost:4317".to_string());
    let service_name = env::var("SERVICE_NAME").unwrap_or_else(|_| "sustoj-judge".to_string());

    let exporter = opentelemetry_otlp::SpanExporter::builder()
        .with_tonic()
        .with_endpoint(otel_addr)
        .build()?;

    let provider = SdkTracerProvider::builder()
        .with_batch_exporter(exporter)
        .with_resource(Resource::builder().with_service_name(service_name).build())
        .build();
    opentelemetry::global::set_tracer_provider(provider.clone());
    let tracer = provider.tracer("sustoj-judge");

    let telemetry = tracing_opentelemetry::layer().with_tracer(tracer);
    
    let fmt_layer = tracing_subscriber::fmt::layer().with_target(false);
    
    let env_filter = tracing_subscriber::EnvFilter::try_from_default_env()
        .unwrap_or_else(|_| tracing_subscriber::EnvFilter::new("info"));

    tracing_subscriber::registry()
        .with(env_filter)
        .with(fmt_layer)
        .with(telemetry)
        .init();

    Ok(provider)
}

#[tokio::main]
async fn main() -> Result<()> {
    // reqwest is built without a bundled crypto provider; use ring (shared with lapin's rustls).
    rustls::crypto::ring::default_provider()
        .install_default()
        .map_err(|_| anyhow::anyhow!("Failed to install rustls crypto provider"))?;

    let tracer_provider = init_tracing().context("Failed to initialize tracing")?;

    let config = Config::from_env();
    let backend_url = config.backend_url.clone();
    let rabbitmq_url = config.rabbitmq_url.clone();
    let judge_secret = config.judge_secret.clone();

    info!("Starting Modular Judge Server...");
    info!("Backend URL: {}", backend_url);
    info!("RabbitMQ URL: {}", rabbitmq_url);
    info!("Containers Dir: {}", config.containers_dir.display());

    // Mount tmpfs onto /tmp so that ssandbox's TempDir (created under /tmp)
    // lives on tmpfs instead of overlayfs. Overlayfs does not support the
    // recursive bind-mount that ssandbox's setup_fs() performs on the TempDir.
    info!("Mounting tmpfs onto /tmp...");
    if let Err(e) = nix::mount::mount(
        Some("tmpfs"),
        "/tmp",
        Some("tmpfs"),
        nix::mount::MsFlags::empty(),
        None::<&str>,
    ) {
        warn!("Failed to mount tmpfs onto /tmp: {:?}", e);
    }

    // Create system directories
    fs::create_dir_all("/tmp/testcases")?;
    fs::create_dir_all("/tmp/judge_build")?;
    fs::create_dir_all("/tmp/judge_run")?;


    // Connect to RabbitMQ
    // Connect to RabbitMQ with retries
    let mut conn = None;
    for i in 0..15 {
        match Connection::connect(&rabbitmq_url, ConnectionProperties::default()).await {
            Ok(c) => {
                conn = Some(c);
                break;
            }
            Err(e) => {
                warn!("Failed to connect to RabbitMQ, retrying... (attempt {}): {}", i + 1, e);
                tokio::time::sleep(std::time::Duration::from_secs(2)).await;
            }
        }
    }
    let conn = conn.context("Failed to connect to RabbitMQ after retries")?;
    let channel = conn.create_channel().await.context("Failed to create RabbitMQ channel")?;

    info!("Declaring queue 'submissions'...");
    channel
        .queue_declare(
            "submissions",
            QueueDeclareOptions {
                durable: true,
                ..Default::default()
            },
            FieldTable::default(),
        )
        .await
        .context("Failed to declare submissions queue")?;

    let mut consumer = channel
        .basic_consume(
            "submissions",
            "judge_consumer",
            BasicConsumeOptions::default(),
            FieldTable::default(),
        )
        .await
        .context("Failed to create RabbitMQ consumer")?;

    // HTTP client for backend APIs
    let mut default_headers = HeaderMap::new();
    default_headers.insert("X-Judge-Server-Secret", HeaderValue::from_str(&judge_secret)?);
    let client = reqwest::Client::builder()
        .default_headers(default_headers)
        .build()?;

    let backend = std::sync::Arc::new(BackendClient::new(client, backend_url));
    let config = std::sync::Arc::new(config);

    let concurrency_limit = std::thread::available_parallelism().map(|n| n.get()).unwrap_or(2).saturating_sub(1).max(1);
    info!("Starting judge server with concurrency limit: {}", concurrency_limit);
    let semaphore = std::sync::Arc::new(tokio::sync::Semaphore::new(concurrency_limit));

    info!("Waiting for submissions...");
    while let Some(delivery) = consumer.next().await {
        let delivery = match delivery {
            Ok(d) => d,
            Err(e) => {
                error!("Error receiving delivery from RabbitMQ: {:?}", e);
                continue;
            }
        };

        let task: SubmissionTask = match serde_json::from_slice(&delivery.data) {
            Ok(t) => t,
            Err(e) => {
                error!("Failed to parse submission task: {:?}. Raw: {:?}", e, String::from_utf8_lossy(&delivery.data));
                let _ = delivery.ack(BasicAckOptions::default()).await;
                continue;
            }
        };

        info!("Picked up submission: {} for problem: {}", task.submission_id, task.problem_id);

        let config_clone = config.clone();
        let backend_clone = backend.clone();
        let permit = semaphore.clone().acquire_owned().await.unwrap();

        tokio::spawn(async move {
            if let Err(e) = process_submission(&config_clone, &backend_clone, task.problem_id, task.submission_id).await {
                error!("Error processing submission {}: {:?}", task.submission_id, e);
                // Report system error to backend
                let _ = backend_clone.set_final_status(
                    task.submission_id,
                    SetFinalStatusRequest {
                        verdict: "SE".to_string(),
                        status: format!("System Error: {:?}", e),
                        time_spent: 0,
                        average_memory_usage: 0,
                    }
                ).await;
            }

            if let Err(e) = delivery.ack(BasicAckOptions::default()).await {
                error!("Failed to ack delivery in RabbitMQ: {:?}", e);
            }
            drop(permit);
        });
    }

    if let Err(e) = tracer_provider.shutdown() {
        error!("Failed to shut down tracer provider: {:?}", e);
    }
    Ok(())
}

#[tracing::instrument(skip(config, backend), fields(submission_id = %submission_id, problem_id = %problem_id))]
async fn process_submission(
    config: &Config,
    backend: &BackendClient,
    problem_id: Uuid,
    submission_id: Uuid,
) -> Result<()> {
    // 1. Fetch submission data
    info!("Fetching submission details...");
    let sub_data = backend.fetch_submission(submission_id).await?;

    // 2. Load container config for this language
    info!("Loading container configuration for language: {}...", sub_data.language);
    let mut container_cfg = match config.load_container_config(&sub_data.language) {
        Ok(cfg) => cfg,
        Err(e) => {
            error!("Failed to load container config: {:?}", e);
            backend
                .set_final_status(
                    submission_id,
                    SetFinalStatusRequest {
                        verdict: "SE".to_string(),
                        status: format!("System Error: Missing container definition for {}", sub_data.language),
                        time_spent: 0,
                        average_memory_usage: 0,
                    },
                )
                .await?;
            return Ok(());
        }
    };

    if sub_data.language == "java" {
        // Strip string literals and comments to avoid false positives
        let re_strings = regex::Regex::new(r#""(?:\\.|[^"\\])*""#).unwrap();
        let re_multiline = regex::Regex::new(r"(?s)/\*.*?\*/").unwrap();
        let re_singleline = regex::Regex::new(r"//.*").unwrap();
        
        let code = re_strings.replace_all(&sub_data.source_code, "");
        let code = re_multiline.replace_all(&code, "");
        let code = re_singleline.replace_all(&code, "");

        let re_class = regex::Regex::new(r"\bclass\s+Main\b").unwrap();
        if re_class.is_match(&code) {
            container_cfg.source_file = "Main.java".to_string();
            container_cfg.compile_cmd = vec!["/usr/bin/javac".to_string(), "/app/Main.java".to_string()];
            container_cfg.run_cmd = vec!["/usr/bin/java".to_string(), "-cp".to_string(), "/app".to_string(), "Main".to_string()];
        }
    }

    // 3. Fetch problem limits
    info!("Fetching problem limits...");
    let limits = backend.fetch_problem_limits(problem_id).await?;

    // 4. Fetch testcases
    info!("Fetching testcases list...");
    let testcases = backend.fetch_testcases(problem_id).await?;

    // 5. Fetch custom checker if any
    info!("Checking for custom checker...");
    let checker_data = backend.fetch_checker(problem_id).await.unwrap_or(None);

    // 6. Setup build/run directories
    let build_dir = PathBuf::from(format!("/tmp/judge_build/{}", submission_id));
    let run_dir = PathBuf::from(format!("/tmp/judge_run/{}", submission_id));
    fs::create_dir_all(&build_dir)?;
    fs::create_dir_all(&run_dir)?;

    // Change ownership to nobody (65534:65534) so the sandbox can access and write to them
    let nobody = nix::unistd::Uid::from_raw(65534);
    let nobody_gid = nix::unistd::Gid::from_raw(65534);
    let _ = nix::unistd::chown(&build_dir, Some(nobody), Some(nobody_gid));
    let _ = nix::unistd::chown(&run_dir, Some(nobody), Some(nobody_gid));

    let mut run_perms = fs::metadata(&run_dir)?.permissions();
    run_perms.set_mode(0o777);
    fs::set_permissions(&run_dir, run_perms.clone())?;
    fs::set_permissions(&build_dir, run_perms)?;

    // 7. Compile the source code inside the sandbox container
    info!("Compiling source code inside the container...");
    let compile_res = container::compile_in_container(
        config,
        &container_cfg,
        &sub_data.source_code,
        &build_dir,
        &run_dir,
        &sub_data.language,
    );

    if let Err(compile_err) = compile_res {
        info!("Compilation failed: {}", compile_err);
        backend
            .set_final_status(
                submission_id,
                SetFinalStatusRequest {
                    verdict: "CE".to_string(),
                    status: format!("Compilation Error: {}", compile_err),
                    time_spent: 0,
                    average_memory_usage: 0,
                },
            )
            .await?;

        let _ = fs::remove_dir_all(&build_dir);
        let _ = fs::remove_dir_all(&run_dir);
        return Ok(());
    }

    info!("Compilation successful. Starting evaluation of {} testcases...", testcases.len());

    let mut max_time_spent = 0i64;
    let mut max_memory_usage = 0i64;
    let mut final_verdict = "AC".to_string();


    // 8. Iterate and evaluate testcases
    for (idx, tc) in testcases.iter().enumerate() {
        info!("Running testcase {} (serial {})...", tc.id, tc.serial);

        // Ensure testcase is cached locally
        let tc_cache_dir = PathBuf::from(format!("/tmp/testcases/{}/{}", problem_id, tc.id));
        fs::create_dir_all(&tc_cache_dir)?;

        let input_path = tc_cache_dir.join("input.txt");
        if !input_path.exists() {
            let bytes = backend.download_testcase_file(problem_id, tc.id, "input").await?;
            fs::write(&input_path, bytes)?;
        }

        let output_path = tc_cache_dir.join("output.txt");
        if tc.has_output && !output_path.exists() {
            let bytes = backend.download_testcase_file(problem_id, tc.id, "output").await?;
            fs::write(&output_path, bytes)?;
        }

        let stdin_content = fs::read_to_string(&input_path).unwrap_or_default();
        let memory_limit_bytes = (limits.memory_limit * 1024.0 * 1024.0) as u64;
        let time_limit_ms = (limits.time_limit * 1000.0) as u64;

        // Run user solution in custom container rootfs
        let run_result = sandbox::run_in_sandbox(
            &container_cfg,
            &container_cfg.run_cmd[0],
            container_cfg.run_cmd.clone(),
            stdin_content,
            time_limit_ms,
            memory_limit_bytes,
            &run_dir,
            container_cfg.read_only_root,
            false, // strict execution mode enabled
        );

        let (verdict, checker_output, time_spent, memory_usage) = match run_result {
            Ok(res) => {
                let time_ms = res.elapsed_cpu_time as i64;
                let mem_bytes = res.peak_memory_usage as i64;

                let (tc_verdict, tc_msg) = if let Some(sandbox_err) = &res.sandbox_error {
                    ("IE".to_string(), format!("Sandbox Setup Error: {}", sandbox_err))
                } else if res.time_limit_exceeded {
                    ("TLE".to_string(), "Time Limit Exceeded".to_string())
                } else if res.memory_limit_exceeded {
                    ("MLE".to_string(), "Memory Limit Exceeded".to_string())
                } else if res.output_limit_exceeded {
                    ("OLE".to_string(), "Output Limit Exceeded".to_string())
                } else if res.runtime_error || res.exit_status_code != 0 {
                    ("RE".to_string(), format!(
                        "Runtime Error (Exit Code: {}, Signal: {}, Stderr: {})",
                        res.exit_status_code, res.signal, res.stderr
                    ))
                } else {
                    // Successful run, perform checker evaluation
                    checker::evaluate_result(
                        config,
                        checker_data.as_ref(),
                        &input_path,
                        &output_path,
                        &res.stdout,
                        &build_dir,
                    )?
                };

                (tc_verdict, tc_msg, time_ms, mem_bytes)
            }
            Err(e) => {
                error!("Sandbox run failed completely: {:?}", e);
                ("SE".to_string(), format!("Sandbox Error: {:?}", e), 0, 0)
            }
        };

        info!("Testcase {} verdict: {}", tc.serial, verdict);

        if time_spent > max_time_spent {
            max_time_spent = time_spent;
        }
        if memory_usage > max_memory_usage {
            max_memory_usage = memory_usage;
        }

        if final_verdict == "AC" && verdict != "AC" {
            final_verdict = verdict.clone();
        }

        // Post testcase results
        backend
            .submit_testcase_result(
                submission_id,
                SubmitTestcaseResultRequest {
                    testcase_id: tc.id,
                    verdict: verdict.clone(),
                    checker_output,
                    time_spent,
                    memory_usage,
                    serial: tc.serial,
                },
            )
            .await?;

        if verdict != "AC" {
            info!(
                "Testcase {} (serial {}) failed with verdict {}. Marking remaining testcases as SKIPPED.",
                tc.id, tc.serial, verdict
            );

            // Mark all remaining unexecuted testcases as SK (Skipped)
            for remaining_tc in &testcases[idx + 1..] {
                let _ = backend
                    .submit_testcase_result(
                        submission_id,
                        SubmitTestcaseResultRequest {
                            testcase_id: remaining_tc.id,
                            verdict: "SK".to_string(),
                            checker_output: "Skipped due to earlier testcase failure".to_string(),
                            time_spent: 0,
                            memory_usage: 0,
                            serial: remaining_tc.serial,
                        },
                    )
                    .await;
            }
            break;
        }
    }

    // 9. Send final grading status
    info!(
        "Evaluation completed. Final Verdict: {}, Max Time: {} ms, Max Memory: {} bytes",
        final_verdict, max_time_spent, max_memory_usage
    );

    let status_text = match final_verdict.as_str() {
        "AC" => "ACCEPTED",
        "WA" => "WRONG ANSWER",
        "TLE" => "TIME LIMIT EXCEEDED",
        "MLE" => "MEMORY LIMIT EXCEEDED",
        "RE" => "RUNTIME ERROR",
        "OLE" => "OUTPUT LIMIT EXCEEDED",
        "SE" => "SYSTEM ERROR",
        _ => "UNKNOWN",
    };

    backend
        .set_final_status(
            submission_id,
            SetFinalStatusRequest {
                verdict: final_verdict,
                status: status_text.to_string(),
                time_spent: max_time_spent,
                average_memory_usage: max_memory_usage,
            },
        )
        .await?;

    // 10. Cleanup
    let _ = fs::remove_dir_all(&build_dir);
    let _ = fs::remove_dir_all(&run_dir);

    Ok(())
}
