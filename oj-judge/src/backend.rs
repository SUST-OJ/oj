use anyhow::{Result};
use reqwest::Client;
use serde::{Deserialize, Serialize};
use uuid::Uuid;

#[derive(Deserialize, Debug)]
pub struct ApiResponse<T> {
    pub success: bool,
    pub data: T,
}

#[derive(Deserialize, Debug, Clone)]
pub struct SubmissionData {
    pub id: Uuid,
    pub problem_id: Uuid,
    pub source_code: String,
    pub language: String,
}

#[derive(Deserialize, Debug, Clone)]
pub struct ProblemLimits {
    pub id: Uuid,
    pub time_limit: f64,   // in seconds
    pub memory_limit: f64, // in MB
}

#[derive(Deserialize, Debug, Clone)]
pub struct Testcase {
    pub id: Uuid,
    pub problem_id: Uuid,
    pub serial: i32,
    pub has_output: bool,
}

#[derive(Deserialize, Debug, Clone)]
pub struct CheckerData {
    pub id: Uuid,
    pub name: String,
    pub source_code: String,
    pub language: String,
    pub is_default: bool,
}

#[derive(Serialize, Debug)]
pub struct SubmitTestcaseResultRequest {
    pub testcase_id: Uuid,
    pub verdict: String,
    pub checker_output: String,
    pub time_spent: i64,    // ms
    pub memory_usage: i64,  // bytes
    pub serial: i32,
}

#[derive(Serialize, Debug)]
pub struct SetFinalStatusRequest {
    pub verdict: String,
    pub status: String,
    pub time_spent: i64,
    pub average_memory_usage: i64,
}

pub struct BackendClient {
    client: Client,
    backend_url: String,
}

impl BackendClient {
    pub fn new(client: Client, backend_url: String) -> Self {
        BackendClient { client, backend_url }
    }

    pub async fn fetch_submission(&self, submission_id: Uuid) -> Result<SubmissionData> {
        let url = format!("{}/v1/submissions/{}", self.backend_url, submission_id);
        let resp = self.client.get(&url).send().await?.error_for_status()?;
        let api_resp: ApiResponse<SubmissionData> = resp.json().await?;
        Ok(api_resp.data)
    }

    pub async fn fetch_problem_limits(&self, problem_id: Uuid) -> Result<ProblemLimits> {
        let url = format!("{}/v1/judge/problems/{}", self.backend_url, problem_id);
        let resp = self.client.get(&url).send().await?.error_for_status()?;
        let api_resp: ApiResponse<ProblemLimits> = resp.json().await?;
        Ok(api_resp.data)
    }

    pub async fn fetch_testcases(&self, problem_id: Uuid) -> Result<Vec<Testcase>> {
        let url = format!("{}/v1/judge/problems/{}/testcases", self.backend_url, problem_id);
        let resp = self.client.get(&url).send().await?.error_for_status()?;
        let api_resp: ApiResponse<Vec<Testcase>> = resp.json().await?;
        Ok(api_resp.data)
    }

    pub async fn fetch_checker(&self, problem_id: Uuid) -> Result<Option<CheckerData>> {
        let url = format!("{}/v1/judge/problems/{}/checker", self.backend_url, problem_id);
        let resp = self.client.get(&url).send().await?;
        if resp.status() == reqwest::StatusCode::NOT_FOUND {
            return Ok(None);
        }
        let resp = resp.error_for_status()?;
        let api_resp: ApiResponse<CheckerData> = resp.json().await?;
        Ok(Some(api_resp.data))
    }

    pub async fn download_testcase_file(&self, problem_id: Uuid, testcase_id: Uuid, file_type: &str) -> Result<Vec<u8>> {
        let url = format!(
            "{}/v1/judge/problems/{}/testcases/{}/file/{}",
            self.backend_url, problem_id, testcase_id, file_type
        );
        let bytes = self.client.get(&url).send().await?.error_for_status()?.bytes().await?;
        Ok(bytes.to_vec())
    }

    pub async fn submit_testcase_result(&self, submission_id: Uuid, req: SubmitTestcaseResultRequest) -> Result<()> {
        let url = format!("{}/v1/judge/submissions/{}/testcases", self.backend_url, submission_id);
        self.client.post(&url).json(&req).send().await?.error_for_status()?;
        Ok(())
    }

    pub async fn set_final_status(&self, submission_id: Uuid, req: SetFinalStatusRequest) -> Result<()> {
        let url = format!("{}/v1/judge/submissions/{}/status", self.backend_url, submission_id);
        self.client.put(&url).json(&req).send().await?.error_for_status()?;
        Ok(())
    }
}
