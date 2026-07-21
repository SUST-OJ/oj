use anyhow::{Context, Result};
use std::fs;
use std::os::unix::fs::PermissionsExt;
use std::path::Path;

use crate::config::ContainerConfig;

pub fn run_in_sandbox(
    container_cfg: &ContainerConfig,
    executable_path: &str,
    executable_args: Vec<String>,
    stdin: String,
    time_limit_ms: u64,
    memory_limit_bytes: u64,
    run_dir: &Path,
    read_only_root: bool,
    disable_strict_mode: bool,
) -> Result<ssandbox::SandboxResult> {
    let mut envs = vec![
        ("PATH".to_string(), "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin".to_string()),
        ("HOME".to_string(), "/tmp".to_string()),
        ("XDG_CACHE_HOME".to_string(), "/tmp".to_string()),
    ];
    for (k, v) in &container_cfg.env {
        envs.push((k.clone(), v.clone()));
    }

    let mut config = ssandbox::SandboxConfig {
        limits: ssandbox::SandboxLimits {
            time_limit: time_limit_ms,
            memory_limit: memory_limit_bytes,
            max_file_size: 16 * 1024 * 1024, // 16 MB max output file
            max_nproc: 50,
        },
        executable_path: executable_path.to_string(),
        executable_args: executable_args.clone(),
        stdin: Some(stdin),
        redirect_stdout: true,
        redirect_stderr: true,
        read_only_root,
        tmp_size: "256m".to_string(),
        disable_strict_mode,
        env: envs,
        ..Default::default()
    };

    // If there is a compiled binary/script inside run_dir (which gets mounted into `/app`),
    // ensure it has permissions 0755
    let binary_path = run_dir.join("solution");
    if binary_path.exists() {
        if let Ok(meta) = fs::metadata(&binary_path) {
            let mut perms = meta.permissions();
            perms.set_mode(0o755);
            let _ = fs::set_permissions(&binary_path, perms);
        }
    }

    // Mount the run_dir to `/app` inside the sandbox.
    // Compilation mounts need ReadWrite, execution mounts can be ReadOnly.
    config.mountpoints = vec![ssandbox::Mountpoint {
        source: run_dir.to_string_lossy().into_owned(),
        target: "/app".to_string(),
        flags: if read_only_root {
            ssandbox::MountFlags::ReadOnly
        } else {
            ssandbox::MountFlags::ReadWrite
        },
    }];

    for dir in &container_cfg.copy_dirs {
        if Path::new(dir).exists() {
            config.mountpoints.push(ssandbox::Mountpoint {
                source: dir.clone(),
                target: dir.clone(),
                flags: ssandbox::MountFlags::ReadOnly,
            });
        } else {
            tracing::debug!("Skipping mountpoint {}, does not exist on host", dir);
        }
    }

    tracing::info!("Creating ssandbox::Sandbox instance...");
    let mut sandbox = match ssandbox::Sandbox::new(config) {
        Ok(s) => s,
        Err(e) => {
            tracing::error!("Failed to create ssandbox::Sandbox: {:?}", e);
            return Err(e);
        }
    };
    tracing::info!("ssandbox::Sandbox instance created successfully!");

    tracing::info!("Calling sandbox.run()...");
    let res = match sandbox.run() {
        Ok(res) => res,
        Err(e) => {
            tracing::error!("sandbox.run() failed: {:?}", e);
            return Err(e).context("Sandbox run failed");
        }
    };
    tracing::info!("sandbox.run() succeeded! Result: {:?}", res);
    Ok(res)
}
