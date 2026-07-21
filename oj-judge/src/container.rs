use crate::config::{Config, ContainerConfig};
use crate::sandbox::run_in_sandbox;
use anyhow::{Context, Result};
use std::fs;
use std::path::{Path, PathBuf};

pub fn ensure_container_mounted(config: &Config, _lang: &str) -> Result<PathBuf> {
    let rootfs = config.get_container_rootfs(_lang);
    if !rootfs.exists() {
        fs::create_dir_all(&rootfs).context("Failed to create container rootfs directory")?;
    }
    Ok(rootfs)
}

pub fn compile_in_container(
    config: &Config,
    container_cfg: &ContainerConfig,
    source_code: &str,
    build_dir: &Path,
    run_dir: &Path,
    lang: &str,
) -> Result<(), String> {
    let rootfs = ensure_container_mounted(config, lang).map_err(|e| e.to_string())?;

    // Write source code to build_dir
    let src_filename = &container_cfg.source_file;
    let src_file = build_dir.join(src_filename);
    fs::write(&src_file, source_code).map_err(|e| e.to_string())?;

    // Copy the source code file to run_dir (which gets mounted to `/app` inside sandbox)
    let run_src_file = run_dir.join(src_filename);
    fs::copy(&src_file, &run_src_file).map_err(|e| e.to_string())?;

    // Setup compilation sandbox parameters
    let compiler_path = &container_cfg.compile_cmd[0];
    let compiler_args = container_cfg.compile_cmd.clone();

    // Compile inside the sandbox
    let compile_res = run_in_sandbox(
        &rootfs,
        compiler_path,
        compiler_args,
        String::new(),
        30000,              // 30 seconds limit for compilation
        1024 * 1024 * 1024, // 1 GB RAM for compilation
        run_dir,
        false,              // read_only_root = false (writable /app mount)
        true,               // disable_strict_mode = true
    );

    match compile_res {
        Ok(res) => {
            if res.exit_status_code != 0 {
                let err_msg = if !res.stderr.is_empty() {
                    res.stderr
                } else if !res.stdout.is_empty() {
                    res.stdout
                } else {
                    format!("Compiler exited with status code {}", res.exit_status_code)
                };
                Err(err_msg)
            } else {
                Ok(())
            }
        }
        Err(e) => Err(format!("Sandbox compile execution failed: {}", e)),
    }
}

pub fn populate_containers_rootfs(config: &Config) -> anyhow::Result<()> {
    tracing::info!("Populating container rootfs directories on startup...");
    if !config.containers_dir.exists() {
        tracing::warn!(
            "Containers directory does not exist: {}",
            config.containers_dir.display()
        );
        return Ok(());
    }

    for entry in fs::read_dir(&config.containers_dir)? {
        let entry = entry?;
        let path = entry.path();
        if !path.is_dir() {
            continue;
        }

        let container_json = path.join("container.json");
        if !container_json.exists() {
            continue;
        }

        let lang = path.file_name().unwrap().to_string_lossy().to_string();
        tracing::info!("Populating rootfs for container: {}", lang);

        let container_cfg = match config.load_container_config(&lang) {
            Ok(cfg) => cfg,
            Err(e) => {
                tracing::error!("Failed to load container config for {}: {:?}", lang, e);
                continue;
            }
        };

        let rootfs = config.get_container_rootfs(&lang);
        fs::create_dir_all(&rootfs)?;

        // Copy each host directory listed in copy_dirs into the rootfs.
        // ssandbox handles all mount isolation (tmpfs, pivot_root, etc.) internally,
        // so we only need plain filesystem copies here.
        for dir in &container_cfg.copy_dirs {
            let host_path = Path::new(dir);
            if !host_path.exists() {
                tracing::warn!("Host directory {} does not exist, skipping", dir);
                continue;
            }

            let rel_dir = dir.strip_prefix('/').unwrap_or(dir);
            let target_dir = rootfs.join(rel_dir);

            // Skip if already populated
            if target_dir.exists() {
                if let Ok(mut entries) = fs::read_dir(&target_dir) {
                    if entries.next().is_some() {
                        tracing::info!(
                            "Directory {} already populated at {}, skipping",
                            dir,
                            target_dir.display()
                        );
                        continue;
                    }
                }
            }

            let parent_dir = target_dir.parent().unwrap();
            fs::create_dir_all(parent_dir)?;

            tracing::info!("Copying {} -> {}", dir, parent_dir.display());
            let status = std::process::Command::new("cp")
                .arg("-a")
                .arg(dir)
                .arg(parent_dir)
                .status()
                .with_context(|| format!("Failed to run cp -a for {}", dir))?;

            if !status.success() {
                anyhow::bail!(
                    "cp -a {} {} failed with status: {:?}",
                    dir,
                    parent_dir.display(),
                    status
                );
            }
        }

        tracing::info!("Container {} rootfs ready at {}", lang, rootfs.display());
    }

    tracing::info!("All container rootfs directories populated.");
    Ok(())
}
