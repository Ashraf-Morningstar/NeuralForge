package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var webFS embed.FS

type ProgressState struct {
	CompletedIDs []string          `json:"completedIds"`
	QuizScores   map[string]bool   `json:"quizScores"`
	Notes        map[string]string `json:"notes"`
	Bookmarks    []string          `json:"bookmarks"`
}

type Store struct {
	mu       sync.RWMutex
	filePath string
	Progress ProgressState `json:"progress"`
}

func NewStore(dataDir string) *Store {
	_ = os.MkdirAll(dataDir, 0o755)
	s := &Store{
		filePath: filepath.Join(dataDir, "neuralforge_progress.json"),
		Progress: ProgressState{
			CompletedIDs: []string{},
			QuizScores:   map[string]bool{},
			Notes:        map[string]string{},
			Bookmarks:    []string{},
		},
	}
	s.load()
	return s
}

func (s *Store) load() {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		return
	}
	var loaded ProgressState
	if json.Unmarshal(raw, &loaded) == nil {
		if loaded.CompletedIDs != nil {
			s.Progress.CompletedIDs = loaded.CompletedIDs
		}
		if loaded.QuizScores != nil {
			s.Progress.QuizScores = loaded.QuizScores
		}
		if loaded.Notes != nil {
			s.Progress.Notes = loaded.Notes
		}
		if loaded.Bookmarks != nil {
			s.Progress.Bookmarks = loaded.Bookmarks
		}
	}
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.Progress, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.filePath, b, 0o644)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func execWithTimeout(ctx context.Context, cwd, bin string, args ...string) (bool, string, string) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = cwd
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return err == nil, stdout.String(), stderr.String()
}

func findPython() string {
	if runtime.GOOS == "windows" {
		if _, err := exec.LookPath("python"); err == nil {
			return "python"
		}
	}
	if _, err := exec.LookPath("python3"); err == nil {
		return "python3"
	}
	return "python"
}

func findDotnet() string {
	if runtime.GOOS == "windows" {
		p := filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "dotnet", "dotnet.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "dotnet"
}

func findJava() string {
	if p, err := exec.LookPath("java"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		candidate := filepath.Join("..", "tools", "jdk-21", "bin", "java.exe")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "java"
}

func runCodeSnippet(lang, code string) (bool, string, string) {
	tmpDir, err := os.MkdirTemp("", "nf-run-*")
	if err != nil {
		return false, "", err.Error()
	}
	defer os.RemoveAll(tmpDir)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	switch strings.ToLower(lang) {
	case "html":
		return true, code, ""
	case "python":
		f := filepath.Join(tmpDir, "main.py")
		_ = os.WriteFile(f, []byte(code), 0o644)
		return execWithTimeout(ctx, tmpDir, findPython(), f)
	case "javascript", "js":
		f := filepath.Join(tmpDir, "main.js")
		_ = os.WriteFile(f, []byte(code), 0o644)
		return execWithTimeout(ctx, tmpDir, "node", f)
	case "typescript", "ts":
		f := filepath.Join(tmpDir, "main.ts")
		_ = os.WriteFile(f, []byte(code), 0o644)
		tsc := "tsc"
		if runtime.GOOS == "windows" {
			cand := filepath.Join(os.Getenv("APPDATA"), "npm", "tsc.cmd")
			if _, err := os.Stat(cand); err == nil {
				tsc = cand
			}
			ok, out, errOut := execWithTimeout(ctx, tmpDir, "cmd.exe", "/c", tsc, "--target", "ES2022", "--module", "CommonJS", "--skipLibCheck", f)
			if !ok {
				return false, out, errOut
			}
		} else {
			ok, out, errOut := execWithTimeout(ctx, tmpDir, tsc, "--target", "ES2022", "--module", "CommonJS", "--skipLibCheck", f)
			if !ok {
				return false, out, errOut
			}
		}
		return execWithTimeout(ctx, tmpDir, "node", filepath.Join(tmpDir, "main.js"))
	case "go":
		f := filepath.Join(tmpDir, "main.go")
		_ = os.WriteFile(f, []byte(code), 0o644)
		return execWithTimeout(ctx, tmpDir, "go", "run", f)
	case "rust":
		src := filepath.Join(tmpDir, "main.rs")
		bin := filepath.Join(tmpDir, "main_bin")
		if runtime.GOOS == "windows" {
			bin += ".exe"
		}
		_ = os.WriteFile(src, []byte(code), 0o644)
		ok, out, errOut := execWithTimeout(ctx, tmpDir, "rustc", src, "-o", bin)
		if !ok && runtime.GOOS == "windows" && strings.Contains(errOut, "link.exe") {
			if rustcPath, err := exec.LookPath("rustc"); err == nil {
				lld := filepath.Join(filepath.Dir(filepath.Dir(rustcPath)), "lib", "rustlib", "x86_64-pc-windows-msvc", "bin", "gcc-ld", "lld-link.exe")
				if _, stErr := os.Stat(lld); stErr == nil {
					ok, out, errOut = execWithTimeout(ctx, tmpDir, "rustc", "-C", "linker="+lld, src, "-o", bin)
				}
			}
			if !ok {
				chkOk, chkOut, chkErr := execWithTimeout(ctx, tmpDir, "rustc", "--emit=metadata", src)
				if chkOk {
					return true, "Type-check & borrow-check PASSED via rustc (install VS C++ Build Tools / Windows SDK to execute native .exe on Windows).", chkErr
				}
				return false, chkOut, chkErr
			}
		}
		if !ok {
			return false, out, errOut
		}
		return execWithTimeout(ctx, tmpDir, bin)
	case "java":
		f := filepath.Join(tmpDir, "Main.java")
		_ = os.WriteFile(f, []byte(code), 0o644)
		return execWithTimeout(ctx, tmpDir, findJava(), f)
	case "csharp", "cs":
		projDir := filepath.Join(tmpDir, "App")
		_ = os.MkdirAll(projDir, 0o755)
		_ = os.WriteFile(filepath.Join(projDir, "App.csproj"), []byte(`<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType><TargetFramework>net8.0</TargetFramework><ImplicitUsings>enable</ImplicitUsings></PropertyGroup></Project>`), 0o644)
		_ = os.WriteFile(filepath.Join(projDir, "Program.cs"), []byte(code), 0o644)
		ctxCs, cancelCs := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancelCs()
		return execWithTimeout(ctxCs, projDir, findDotnet(), "run", "--nologo")
	case "sql":
		sqlFile := filepath.Join(tmpDir, "query.sql")
		pyFile := filepath.Join(tmpDir, "run_sql.py")
		_ = os.WriteFile(sqlFile, []byte(code), 0o644)
		_ = os.WriteFile(pyFile, []byte("import sqlite3, sys\nconn=sqlite3.connect(':memory:')\ncur=conn.cursor()\nsql=open(sys.argv[1],encoding='utf-8').read()\nfor s in [x.strip() for x in sql.split(';') if x.strip()]:\n    cur.execute(s)\n    if cur.description:\n        cols=[d[0] for d in cur.description]\n        print(' | '.join(cols))\n        for r in cur.fetchall(): print(' | '.join(str(x) for x in r))\n    else:\n        print(f'Executed OK (rows: {cur.rowcount})')\nconn.commit()\n"), 0o644)
		return execWithTimeout(ctx, tmpDir, findPython(), pyFile, sqlFile)
	case "bash":
		f := filepath.Join(tmpDir, "script.sh")
		_ = os.WriteFile(f, []byte(strings.ReplaceAll(code, "\r\n", "\n")), 0o644)
		bash := "bash"
		if runtime.GOOS == "windows" {
			gb := `C:\Program Files\Git\bin\bash.exe`
			if _, err := os.Stat(gb); err == nil {
				bash = gb
			}
		}
		return execWithTimeout(ctx, tmpDir, bash, f)
	default:
		return false, "", fmt.Sprintf("Runtime execution not configured for '%s'. Copy into a starter template.", lang)
	}
}

func checkEnvironment() []map[string]any {
	tools := []struct {
		Name     string
		Category string
		Cmd      string
	}{
		{"Python", "Core / AI", findPython()},
		{"Go (Golang)", "SWE Core", "go"},
		{"Rust (rustc)", "SWE Core", "rustc"},
		{"Java (JDK)", "SWE Core", findJava()},
		{"C# (.NET SDK)", "SWE Core", findDotnet()},
		{"C++ (g++)", "SWE Core", "g++"},
		{"Node.js", "SWE Core", "node"},
		{"R (Rscript)", "AI / Stats", "Rscript"},
		{"Docker", "DevOps / MLOps", "docker"},
		{"Kubernetes (kubectl)", "DevOps / MLOps", "kubectl"},
		{"Terraform", "DevOps / IaC", "terraform"},
		{"Git", "Tools", "git"},
		{"VS Code", "IDEs", "code"},
	}

	out := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		p, err := exec.LookPath(t.Cmd)
		if err != nil && filepath.IsAbs(t.Cmd) {
			if _, stErr := os.Stat(t.Cmd); stErr == nil {
				p = t.Cmd
				err = nil
			}
		}
		out = append(out, map[string]any{
			"name":     t.Name,
			"category": t.Category,
			"ok":       err == nil,
			"path":     p,
		})
	}
	return out
}

func NewServerMux(store *Store) http.Handler {
	mux := http.NewServeMux()
	subWeb, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	fileServer := http.FileServer(http.FS(subWeb))

	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"app":     "NeuralForge",
			"version": "1.0.0",
			"os":      runtime.GOOS,
			"arch":    runtime.GOARCH,
		})
	})

	mux.HandleFunc("/api/env", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"tools": checkEnvironment()})
	})

	mux.HandleFunc("/api/progress", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			store.mu.RLock()
			p := store.Progress
			store.mu.RUnlock()
			writeJSON(w, http.StatusOK, p)
		case http.MethodPost:
			var next ProgressState
			if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			store.mu.Lock()
			store.Progress = next
			err := store.saveLocked()
			store.mu.Unlock()
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "progress": next})
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
	})

	mux.HandleFunc("/api/run", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		var req struct {
			Language string `json:"language"`
			Code     string `json:"code"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		ok, stdout, stderr := runCodeSnippet(req.Language, req.Code)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     ok,
			"stdout": stdout,
			"stderr": stderr,
		})
	})

	mux.Handle("/", fileServer)
	return mux
}

func main() {
	port := flag.Int("port", 4848, "HTTP port")
	noBrowser := flag.Bool("no-browser", false, "Do not auto-open browser")
	flag.Parse()

	wd, err := os.Getwd()
	if err != nil {
		wd = "."
	}
	store := NewStore(filepath.Join(wd, "data"))
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatalf("Listen error: %v", err)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d", *port)
	log.Printf("NeuralForge v1.0.0 (%s/%s) running at %s", runtime.GOOS, runtime.GOARCH, url)
	if !*noBrowser {
		openBrowser(url)
	}
	log.Fatal(http.Serve(ln, NewServerMux(store)))
}
