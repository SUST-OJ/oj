---
marp: true
theme: default
class: lead
paginate: true
backgroundColor: #f8f9fa
style: |
  section {
    font-size: 95%;
  }
---

# **SUST-OJ**
## Shahjalal University of Science and Technology Online Judge

A comprehensive platform for competitive programming, algorithmic problem solving, and automated code judging.

---

# **Our Team**

- **MD Gaziur Rahman Noor** - 2024331063
- **Shahnoor Islam Prantik** - 2024331071
- **Muhtaseem Al Mahmud** - 2024331113
- **Hossain Mohammad Nahdi** - 2024331013
- **Sheikh Ibnul Islam** - 2024331028

---

# **Features: Problem Draft**

- **Problem Creation:** Instructors and problem setters can create, edit, and draft algorithmic problems before publishing.
- **Rich Formatting:** Support for Markdown and LaTeX in problem descriptions.
- **Testcase Management:** Easily upload and manage input/output testcases for each problem.

---

# **Features: Solution Submission**

- **Multi-language Support:** Submit solutions in various different programming languages (e.g., C, C++, Java, Python, Rust, Go).
- **Real-time Feedback:** Get instant feedback on your submissions including Execution Time and Memory Usage.
- **Verdict Insights:** Clear categorization of verdicts such as Accepted (AC), Wrong Answer (WA), Time Limit Exceeded (TLE), and Memory Limit Exceeded (MLE).

---

# **Features: Student Verification**

- **Automatic Verification:** Seamlessly verify university student identity using official student `.edu` emails.
- **Manual Verification:** Option to upload University ID cards for manual verification by administrators.
- **Secure Access:** Ensures platform integrity and restricts official contests to verified university students.

---

# **Software Architecture**

A modern, scalable microservices architecture:

![System Architecture Diagram](./system-diagram-simple.jpg)

- **Frontend (`oj-front`):** Built with **SvelteKit** and Vite for a fast, reactive user interface.
- **Backend API (`oj-back`):** Written in **Go (Gin framework)** with PostgreSQL database and RustFS/S3 for object storage.
- **Observability:** Integrated with **OpenTelemetry** and Jaeger for distributed tracing.
- **Judging & Sandboxing:** Dedicated, isolated worker services built in **Rust** for maximum performance and security.

---

# **Sandboxing (`ssandbox`)**

A highly secure, Rust-based sandboxing environment to safely execute untrusted code.

- **Resource Limits:** Strict enforcement of constraints:
  - **Time Limit** (e.g., 2000ms)
  - **Memory Limit** (e.g., 256 MB)
  - **File Size Limit** (preventing large output files)
  - **Process Limit** (preventing fork bombs)
- **Lightweight Containerization:** Utilizes Linux namespaces, `cgroup` for resource control, `pivot_root` for secure filesystem isolation, and `seccomp` for system call filtering.

---

# **Judging (`oj-judge`)**

The core evaluation engine written in Rust for compiling and testing user code.

- **Configuration:** Language runtime environments and commands are declaratively defined using `container.json`.
- **Workflow:** 
  1. Fetches the submitted code and language environment.
  2. Compiles the code securely.
  3. Executes against hidden testcases inside `ssandbox`.
  4. Compares outputs and generates the final verdict.
- **Scalability:** Capable of running multiple concurrent judging workers to handle high submission loads during contests.

---

# **Deployment Strategy**

Automated, cloud-native deployment pipeline:

- **Containerization:** All services (Frontend, Backend, Judge, Sandbox) are fully Dockerized.
- **Orchestration:** Managed using **Kubernetes** to ensure high availability, automatic scaling, and self-healing.
- **Infrastructure as Code:** Cloud resources and infrastructure are provisioned dynamically using **Terraform**.
- **Observability Stack:** Comprehensive monitoring and logging enabled in production via OpenTelemetry.

---

# **Thank You**

**Live Link:** [https://sustoj.axcerus.com](https://sustoj.axcerus.com)
