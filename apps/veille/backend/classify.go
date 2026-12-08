package main

import (
	"errors"
	"strings"
)

var errNotNumber = errors.New("not a number")

// Lobsters tags mapped to sections. Tags absent here say nothing.
var lobstersTagSection = map[string]string{
	"devops": "infra", "distributed": "infra", "networking": "infra", "databases": "infra", "virtualization": "infra",
	"linux": "linux", "unix": "linux", "freebsd": "linux", "openbsd": "linux", "netbsd": "linux", "nix": "linux",
	"osdev": "linux", "performance": "linux", "kernel": "linux",
	"security": "secu", "privacy": "secu", "crypto": "secu", "cryptography": "secu", "reversing": "secu",
	"programming": "dev", "go": "dev", "rust": "dev", "c": "dev", "c++": "dev", "python": "dev", "zig": "dev",
	"haskell": "dev", "lisp": "dev", "ocaml": "dev", "plt": "dev", "compilers": "dev", "testing": "dev",
	"api": "dev", "web": "dev", "javascript": "dev", "elixir": "dev", "erlang": "dev", "java": "dev",
	"swift": "dev", "wasm": "dev", "debugging": "dev", "practices": "dev", "formalmethods": "dev", "scaling": "infra",
	"ai": "ia", "vibecoding": "ia",
	"hardware": "hard", "retrocomputing": "hard", "mobile": "hard",
	"science": "sci", "math": "sci", "physics": "sci", "biology": "sci", "space": "sci",
	"release": "oss", "show": "oss", "law": "oss", "culture": "", "person": "", "historical": "",
}

// Keyword lists per section, matched as whole words of a lowercased
// title. The first section with the most hits wins.
var sectionKeywords = map[string][]string{
	"infra": {"kubernetes", "k8s", "kubectl", "helm", "argo", "argocd", "flux", "gitops", "terraform", "opentofu",
		"ansible", "docker", "container", "containers", "podman", "sre", "outage", "postmortem", "post-mortem",
		"incident", "observability", "prometheus", "grafana", "opentelemetry", "aws", "gcp", "azure", "cloud",
		"cloudflare", "proxmox", "homelab", "ceph", "nginx", "dns", "bgp", "network", "networking", "load",
		"balancer", "cdn", "postgres", "postgresql", "sqlite", "database", "databases", "redis", "kafka",
		"etcd", "istio", "cilium", "envoy", "devops", "deploy", "deployment", "nas", "zfs", "s3", "serverless",
		"talos", "k3s", "nomad", "vault", "tailscale", "wireguard", "ipv6", "datacenter", "uptime", "latency"},
	"linux": {"linux", "kernel", "systemd", "ebpf", "bpf", "debian", "ubuntu", "fedora", "arch", "nixos", "nix",
		"freebsd", "openbsd", "unix", "posix", "glibc", "musl", "wayland", "x11", "gnome", "kde", "btrfs", "ext4",
		"filesystem", "scheduler", "io_uring", "syscall", "syscalls", "shell", "bash", "zsh", "terminal",
		"emacs", "vim", "neovim", "gcc", "linker", "boot", "init", "distro", "mesa", "drivers", "driver"},
	"secu": {"security", "vulnerability", "vulnerabilities", "cve", "exploit", "exploits", "malware", "ransomware",
		"breach", "breached", "hack", "hacked", "hackers", "phishing", "backdoor", "zero-day", "0day", "attack",
		"attacks", "attackers", "cryptography", "encryption", "tls", "ssh", "openssh", "authentication", "passkeys",
		"password", "passwords", "privacy", "surveillance", "spyware", "botnet", "supply-chain", "rce", "xss",
		"sandbox", "fuzzing", "apt", "leak", "leaked", "cisa", "nsa", "pwn", "jailbreak", "infostealer"},
	"dev": {"rust", "golang", "go", "python", "typescript", "javascript", "java", "kotlin", "swift", "zig", "c++",
		"haskell", "ocaml", "lisp", "clojure", "elixir", "compiler", "compilers", "programming", "programmer",
		"programmers", "code", "coding", "software", "engineering", "engineers", "developer", "developers",
		"api", "git", "github", "refactoring", "testing", "tests", "debugging", "type", "types", "async",
		"concurrency", "memory", "performance", "wasm", "webassembly", "llvm", "sql", "regex", "algorithm",
		"algorithms", "library", "browser", "css", "html", "web"},
	"ia": {"ai", "llm", "llms", "gpt", "chatgpt", "openai", "anthropic", "claude", "gemini", "deepmind", "llama",
		"mistral", "qwen", "deepseek", "model", "models", "transformer", "transformers", "neural", "inference",
		"training", "fine-tuning", "rag", "agent", "agents", "agentic", "mcp", "prompt", "prompts", "embedding",
		"embeddings", "diffusion", "machine", "learning", "ml", "copilot", "cursor", "codex", "reasoning",
		"benchmark", "alignment", "agi", "tokens", "gpu", "gpus", "nvidia", "vllm", "ollama", "hugging"},
	"hard": {"hardware", "chip", "chips", "cpu", "cpus", "risc-v", "riscv", "arm", "x86", "fpga", "asic",
		"semiconductor", "semiconductors", "tsmc", "intel", "amd", "raspberry", "arduino", "esp32", "microcontroller",
		"pcb", "soldering", "electronics", "circuit", "oscilloscope", "keyboard", "battery", "batteries",
		"usb", "display", "e-ink", "sensor", "robot", "robotics", "3d", "printer", "printing", "radio",
		"sdr", "firmware", "reverse-engineering", "teardown", "transistor", "lithography", "euv", "silicon"},
	"sci": {"science", "scientists", "physics", "quantum", "math", "mathematics", "mathematician", "theorem",
		"proof", "biology", "cell", "cells", "gene", "genes", "genome", "dna", "rna", "protein", "proteins",
		"brain", "neuroscience", "climate", "carbon", "energy", "fusion", "nuclear", "solar", "space", "nasa",
		"esa", "telescope", "galaxy", "star", "planet", "mars", "moon", "asteroid", "universe", "cosmology",
		"chemistry", "evolution", "species", "fossil", "virus", "vaccine", "cancer", "medicine", "drug", "study",
		"researchers", "paper", "experiment", "particle", "ocean", "earthquake", "archaeology"},
	"oss": {"open-source", "opensource", "foss", "licensing", "gpl", "agpl", "mit", "apache",
		"maintainer", "maintainers", "fork", "forked", "self-hosted", "selfhosted", "self-host", "tui", "cli",
		"released", "v1.0", "1.0"},
}

// Keywords that name their section without doubt count twice. A title
// needs two points (two plain keywords or one strong one) to get a
// section from its words alone: a single generic word ("laptop",
// "license", "model") is not enough.
var strongKeywords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`kubernetes k8s kubectl helm gitops terraform opentofu prometheus grafana opentelemetry proxmox homelab ceph istio cilium etcd talos k3s sre postmortem post-mortem observability
		linux kernel systemd ebpf bpf debian ubuntu fedora nixos freebsd openbsd io_uring wayland btrfs glibc
		cve vulnerability vulnerabilities exploit exploits malware ransomware phishing backdoor zero-day 0day cryptography encryption rce xss spyware infostealer botnet
		rust golang typescript compiler compilers llvm webassembly wasm haskell ocaml zig
		llm llms gpt chatgpt openai anthropic claude gemini deepmind transformer transformers inference fine-tuning rag agentic mcp diffusion embeddings
		fpga asic semiconductor semiconductors tsmc risc-v riscv microcontroller esp32 arduino pcb soldering oscilloscope lithography euv transistor
		physics physicists mathematics mathematician theorem neuroscience genome protein proteins cosmology telescope astronomers biology climate quantum
		open-source opensource foss gpl agpl self-hosted selfhosted`) {
		strongKeywords[w] = true
	}
	for _, w := range []string{"physicists", "astronomers", "biologists", "mathematicians", "chemists"} {
		sectionKeywords["sci"] = append(sectionKeywords["sci"], w)
	}
}

// classify guesses the section of a story from its Lobsters tags, then
// from the words of its title. It returns "" when nothing matches well
// enough.
func classify(title string, tags []string) string {
	counts := map[string]int{}
	for _, t := range tags {
		if sec := lobstersTagSection[strings.ToLower(t)]; sec != "" {
			counts[sec] += 3
		}
	}
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return r == ' ' || r == ',' || r == ':' || r == ';' || r == '(' || r == ')' || r == '"' || r == '\'' || r == '?' || r == '!' || r == '/' || r == '’'
	}) {
		words[strings.Trim(w, ".")] = true
	}
	if strings.HasPrefix(strings.ToLower(title), "show hn") {
		counts["oss"]++
	}
	for _, sec := range sections {
		for _, kw := range sectionKeywords[sec.ID] {
			if words[kw] {
				counts[sec.ID]++
				if strongKeywords[kw] {
					counts[sec.ID]++
				}
			}
		}
	}
	best, bestN := "", 1
	for _, sec := range sections {
		if counts[sec.ID] > bestN {
			best, bestN = sec.ID, counts[sec.ID]
		}
	}
	return best
}
