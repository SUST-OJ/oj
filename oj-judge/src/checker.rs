use crate::backend::CheckerData;
use crate::config::Config;
use crate::sandbox::run_in_sandbox;
use anyhow::{Context, Result};
use std::fs;
use std::os::unix::fs::PermissionsExt;
use std::path::Path;
use std::process::Command;

pub fn evaluate_result(
    config: &Config,
    checker_data: Option<&CheckerData>,
    input_path: &Path,
    expected_output_path: &Path,
    user_stdout: &str,
    build_dir: &Path,
) -> Result<(String, String)> {
    if checker_data.is_none() {
        // Default Checker
        let expected = fs::read_to_string(expected_output_path).unwrap_or_default();
        if compare_outputs(user_stdout, &expected) {
            return Ok(("AC".to_string(), "Success".to_string()));
        } else {
            return Ok(("WA".to_string(), "Wrong Answer".to_string()));
        }
    }

    let checker = checker_data.unwrap();
    tracing::info!("Running custom checker: {} (lang: {})", checker.name, checker.language);

    // Write user stdout to a temporary file
    let user_output_file = build_dir.join("user_output.txt");
    fs::write(&user_output_file, user_stdout)?;

    let checker_lang = &checker.language;
    let checker_source = &checker.source_code;

    // Check if we need to compile the checker
    let checker_exec_path = build_dir.join("checker");
    if !checker_exec_path.exists() && (checker_lang == "cpp" || checker_lang == "cpp17" || checker_lang == "cpp20" || checker_lang == "c") {
        let checker_src_file = build_dir.join("checker_src.cpp");
        fs::write(&checker_src_file, checker_source)?;

        let compiler = if checker_lang == "c" { "gcc" } else { "g++" };
        tracing::info!("Compiling custom checker with {}...", compiler);
        let output = Command::new(compiler)
            .arg("-O3")
            .arg("-std=c++20")
            .arg(&checker_src_file)
            .arg("-o")
            .arg(&checker_exec_path)
            .output()?;

        if !output.status.success() {
            let compile_err = String::from_utf8_lossy(&output.stderr).into_owned();
            return Ok(("SE".to_string(), format!("Custom Checker Compilation Failed: {}", compile_err)));
        }
    }

    // Copy input and expected output to the build_dir
    let run_input = build_dir.join("input.txt");
    fs::copy(input_path, &run_input)?;

    let run_expected = build_dir.join("expected.txt");
    if expected_output_path.exists() {
        fs::copy(expected_output_path, &run_expected)?;
    } else {
        fs::write(&run_expected, "")?;
    }

    // Determine command to run checker inside sandbox
    let checker_container_cfg = config.load_container_config(checker_lang).context("Failed to load checker container config")?;
    let exec_path: String;
    let exec_args: Vec<String>;

    if checker_lang == "python" || checker_lang == "python3" {
        let checker_script = build_dir.join("checker.py");
        fs::write(&checker_script, checker_source)?;
        exec_path = "/usr/bin/python3".to_string();
        exec_args = vec![
            "/usr/bin/python3".to_string(),
            "/app/checker.py".to_string(),
            "/app/input.txt".to_string(),
            "/app/user_output.txt".to_string(),
            "/app/expected.txt".to_string(),
        ];
    } else {
        // C++ compiled checker
        if let Ok(meta) = fs::metadata(&checker_exec_path) {
            let mut perms = meta.permissions();
            perms.set_mode(0o755);
            let _ = fs::set_permissions(&checker_exec_path, perms);
        }
        exec_path = "/app/checker".to_string();
        exec_args = vec![
            "/app/checker".to_string(),
            "/app/input.txt".to_string(),
            "/app/user_output.txt".to_string(),
            "/app/expected.txt".to_string(),
        ];
    }

    // Run checker inside sandbox
    let sandbox_res = run_in_sandbox(
        &checker_container_cfg,
        &exec_path,
        exec_args,
        String::new(),
        10000,             // 10s checker time limit
        256 * 1024 * 1024, // 256MB RAM limit
        build_dir,         // mount build_dir to /app
        true,              // read_only_root = true
        true,              // disable_strict_mode = true
    );

    match sandbox_res {
        Ok(res) => {
            if let Some(sandbox_err) = res.sandbox_error {
                return Err(anyhow::anyhow!("Checker sandbox setup error: {}", sandbox_err));
            }
            let checker_msg = if !res.stderr.is_empty() {
                res.stderr.trim().to_string()
            } else if !res.stdout.is_empty() {
                res.stdout.trim().to_string()
            } else {
                "Custom checker completed".to_string()
            };

            if res.exit_status_code == 0 {
                Ok(("AC".to_string(), checker_msg))
            } else {
                Ok(("WA".to_string(), format!("Wrong Answer. Feedback: {}", checker_msg)))
            }
        }
        Err(e) => Ok(("SE".to_string(), format!("Custom Checker Execution Failed: {}", e))),
    }
}

pub fn compare_outputs(actual: &str, expected: &str) -> bool {
    let actual_lines: Vec<&str> = actual.lines().map(|l| l.trim_end()).collect();
    let expected_lines: Vec<&str> = expected.lines().map(|l| l.trim_end()).collect();

    let mut actual_len = actual_lines.len();
    while actual_len > 0 && actual_lines[actual_len - 1].is_empty() {
        actual_len -= 1;
    }

    let mut expected_len = expected_lines.len();
    while expected_len > 0 && expected_lines[expected_len - 1].is_empty() {
        expected_len -= 1;
    }

    if actual_len != expected_len {
        return false;
    }

    for i in 0..actual_len {
        if actual_lines[i] != expected_lines[i] {
            return false;
        }
    }

    true
}
