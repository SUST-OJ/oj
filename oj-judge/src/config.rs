use serde::Deserialize;
use std::fs;
use std::path::PathBuf;

#[derive(Clone, Debug)]
pub struct Config {
    pub backend_url: String,
    pub judge_secret: String,
    pub rabbitmq_url: String,
    pub containers_dir: PathBuf,
}

#[allow(dead_code)]
#[derive(Deserialize, Clone, Debug)]
pub struct ContainerConfig {
    pub name: String,
    pub compile_cmd: Vec<String>,
    pub run_cmd: Vec<String>,
    pub source_file: String,
    #[serde(default = "default_read_only_root")]
    pub read_only_root: bool,
    #[serde(default)]
    pub copy_dirs: Vec<String>,
    #[serde(default)]
    pub env: std::collections::HashMap<String, String>,
}

fn default_read_only_root() -> bool {
    true
}

impl Config {
    pub fn from_env() -> Self {
        let backend_url = std::env::var("BACKEND_URL").unwrap_or_else(|_| "http://app:3437".to_string());
        let judge_secret = std::env::var("JUDGE_SECRET").unwrap_or_else(|_| "judgesecret".to_string());
        let rabbitmq_url = std::env::var("RABBITMQ_URL").unwrap_or_else(|_| "amqp://guest:guest@rabbitmq:5672".to_string());
        let containers_dir = PathBuf::from(std::env::var("CONTAINERS_DIR").unwrap_or_else(|_| "./containers".to_string()));

        Config {
            backend_url,
            judge_secret,
            rabbitmq_url,
            containers_dir,
        }
    }

    pub fn load_container_config(&self, lang: &str) -> anyhow::Result<ContainerConfig> {
        let lang_mapped = match lang {
            "cpp17" | "cpp20" | "cpp" => "cpp",
            "c" => "c",
            "python" | "python3" => "python",
            "go" => "go",
            "rust" => "rust",
            "java" => "java",
            other => other,
        };

        let config_path = self.containers_dir.join(lang_mapped).join("container.json");
        let content = fs::read_to_string(&config_path)
            .map_err(|e| anyhow::anyhow!("Failed to read container.json at {}: {}", config_path.display(), e))?;
        
        let container_cfg: ContainerConfig = serde_json::from_str(&content)?;
        Ok(container_cfg)
    }

    pub fn get_container_rootfs(&self, lang: &str) -> PathBuf {
        let lang_mapped = match lang {
            "cpp17" | "cpp20" | "cpp" => "cpp",
            "c" => "c",
            "python" | "python3" => "python",
            "go" => "go",
            "rust" => "rust",
            "java" => "java",
            other => other,
        };
        self.containers_dir.join(lang_mapped).join("rootfs")
    }
}
