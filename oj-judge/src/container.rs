use crate::config::ContainerConfig;
use crate::sandbox::run_in_sandbox;
use anyhow::Result;
use std::fs;
use std::path::Path;

pub fn compile_in_container(
    _config: &crate::config::Config,
    container_cfg: &ContainerConfig,
    source_code: &str,
    build_dir: &Path,
    run_dir: &Path,
    _lang: &str,
) -> Result<(), String> {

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
        container_cfg,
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
            if let Some(sandbox_err) = res.sandbox_error {
                return Err(format!("Sandbox setup error: {}", sandbox_err));
            }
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
