const state = {
  categories: [],
  track: "all",
  active: null,
  progress: { completedIds: [], quizScores: {}, notes: {}, bookmarks: [] },
  voiceActive: false,
};

const $ = (id) => document.getElementById(id);

function allLessons() {
  return state.categories.flatMap((c) => c.lessons.map((l) => ({ ...l, catTitle: c.title, track: c.track })));
}

function updateProgress() {
  const total = allLessons().length;
  const done = (state.progress.completedIds || []).length;
  $("progress-label").textContent = `${done} / ${total}`;
  $("progress-fill").style.width = `${total ? Math.round((done / total) * 100) : 0}%`;
}

async function saveProgress() {
  await fetch("/api/progress", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(state.progress),
  });
  updateProgress();
  renderNav();
}

function renderNav() {
  const q = ($("search-input").value || "").trim().toLowerCase();
  const nav = $("curriculum-nav");
  nav.innerHTML = "";

  for (const cat of state.categories) {
    if (state.track !== "all" && cat.track !== state.track) continue;
    const matched = cat.lessons.filter(
      (l) => !q || l.title.toLowerCase().includes(q) || l.summary.toLowerCase().includes(q) || cat.title.toLowerCase().includes(q)
    );
    if (!matched.length) continue;

    const hdr = document.createElement("div");
    hdr.className = "cat-title";
    hdr.textContent = cat.title;
    nav.appendChild(hdr);

    for (const l of matched) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "lesson-btn" + (state.active?.id === l.id ? " active" : "");
      const done = (state.progress.completedIds || []).includes(l.id);
      btn.innerHTML = `<span>${l.title}</span>${done ? '<span class="ok">✓</span>' : ""}`;
      btn.addEventListener("click", () => selectLesson(l, cat.title));
      nav.appendChild(btn);
    }
  }
}

function selectLesson(lesson, catTitle) {
  state.active = { ...lesson, catTitle };
  $("lesson-cat").textContent = catTitle;
  $("lesson-title").textContent = lesson.title;
  $("lesson-summary").textContent = lesson.summary;
  $("lang-select").value = lesson.language || "python";
  $("code-editor").value = lesson.code;
  $("lesson-notes").value = (state.progress.notes && state.progress.notes[lesson.id]) || "";

  const ul = $("lesson-points");
  ul.innerHTML = "";
  for (const p of lesson.keyPoints || []) {
    const li = document.createElement("li");
    li.textContent = p;
    ul.appendChild(li);
  }

  const done = (state.progress.completedIds || []).includes(lesson.id);
  $("btn-complete").textContent = done ? "Completed ✓" : "Mark Completed";

  $("quiz-q").textContent = lesson.quiz?.question || "";
  const opts = $("quiz-opts");
  opts.innerHTML = "";
  $("quiz-fb").textContent = "";
  (lesson.quiz?.options || []).forEach((opt, idx) => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "opt";
    b.textContent = opt;
    b.addEventListener("click", () => {
      opts.querySelectorAll(".opt").forEach((x) => x.classList.remove("correct", "wrong"));
      if (idx === lesson.quiz.answerIndex) {
        b.classList.add("correct");
        $("quiz-fb").textContent = "Correct! " + lesson.quiz.explanation;
        state.progress.quizScores[lesson.id] = true;
        if (!state.progress.completedIds.includes(lesson.id)) state.progress.completedIds.push(lesson.id);
        saveProgress();
      } else {
        b.classList.add("wrong");
        $("quiz-fb").textContent = "Try again! " + lesson.quiz.explanation;
      }
    });
    opts.appendChild(b);
  });

  $("html-preview").classList.add("hidden");
  $("code-out").classList.remove("hidden");
  $("code-out").textContent = 'Click "Run Code Live" to execute.';
  $("run-status").textContent = "";
  switchView("learn");
  renderNav();
}

async function runCode() {
  const language = $("lang-select").value;
  const code = $("code-editor").value;
  $("run-status").textContent = "Running...";
  if (language === "html") {
    $("code-out").classList.add("hidden");
    $("html-preview").classList.remove("hidden");
    $("html-preview").srcdoc = code;
    $("run-status").textContent = "Rendered live";
    return;
  }
  $("html-preview").classList.add("hidden");
  $("code-out").classList.remove("hidden");
  const res = await fetch("/api/run", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ language, code }),
  });
  const data = await res.json();
  $("code-out").textContent = [data.stdout, data.stderr].filter(Boolean).join("\n").trim() || "(No output)";
  $("code-out").style.color = data.ok ? "#6ee7b7" : "#fca5a5";
  $("run-status").textContent = data.ok ? "Exited 0" : "Failed";
}

async function loadEnv() {
  const data = await (await fetch("/api/env")).json();
  const list = $("env-list");
  list.innerHTML = "";
  for (const t of data.tools || []) {
    const card = document.createElement("div");
    card.className = "env-card";
    card.innerHTML = `<div><strong>${t.name}</strong><div class="muted">${t.category}</div></div><span class="${t.ok ? "ok" : "miss"}">${t.ok ? "READY" : "MISSING"}</span>`;
    list.appendChild(card);
  }
}

function switchView(v) {
  const isLearn = v === "learn";
  $("tab-learn").classList.toggle("active", isLearn);
  $("tab-env").classList.toggle("active", !isLearn);
  $("view-learn").classList.toggle("active", isLearn);
  $("view-env").classList.toggle("active", !isLearn);
  if (!isLearn) loadEnv();
}

function setupVoiceNotes() {
  const SR = window.SpeechRecognition || window.webkitSpeechRecognition;
  if (!SR) {
    $("btn-voice").disabled = true;
    return;
  }
  let committed = "";
  let interim = "";
  let restarting = false;

  function launch() {
    if (!state.voiceActive) return;
    const rec = new SR();
    rec.continuous = true;
    rec.interimResults = true;
    rec.onresult = (e) => {
      let f = "", im = "";
      for (let i = e.resultIndex; i < e.results.length; i++) {
        if (e.results[i].isFinal) f += e.results[i][0].transcript + " ";
        else im += e.results[i][0].transcript;
      }
      if (f.trim()) { committed = (committed + " " + f.trim()).trim(); interim = ""; }
      else interim = im.trim();
      const val = (committed + (interim ? " " + interim : "")).trim();
      $("lesson-notes").value = val;
      if (state.active) state.progress.notes[state.active.id] = val;
    };
    rec.onend = () => {
      if (interim) { committed = (committed + " " + interim).trim(); interim = ""; $("lesson-notes").value = committed; }
      if (state.voiceActive && !restarting) {
        restarting = true;
        setTimeout(() => { restarting = false; if (state.voiceActive) launch(); }, 120);
      } else if (!state.voiceActive) {
        saveProgress();
      }
    };
    try { rec.start(); } catch (_e) { setTimeout(() => { if (state.voiceActive) launch(); }, 250); }
    state._rec = rec;
  }

  $("btn-voice").addEventListener("click", () => {
    state.voiceActive = !state.voiceActive;
    if (state.voiceActive) {
      committed = $("lesson-notes").value.trim();
      $("btn-voice").textContent = "⏹ Stop Voice Notes";
      $("btn-voice").classList.add("btn-rec");
      $("voice-status").textContent = "Listening continuously...";
      launch();
    } else {
      $("btn-voice").textContent = "🎙 Start Voice Notes";
      $("btn-voice").classList.remove("btn-rec");
      $("voice-status").textContent = "Notes saved.";
      if (state._rec) try { state._rec.stop(); } catch (_e) {}
    }
  });
}

async function init() {
  if (localStorage.getItem("nf-theme") === "light") document.body.classList.add("light");
  const [cur, prog] = await Promise.all([
    fetch("/curriculum.json").then((r) => r.json()),
    fetch("/api/progress").then((r) => r.json()),
  ]);
  state.categories = cur.categories || [];
  state.progress = { completedIds: [], quizScores: {}, notes: {}, bookmarks: [], ...prog };
  updateProgress();
  renderNav();
  if (state.categories[0]?.lessons[0]) selectLesson(state.categories[0].lessons[0], state.categories[0].title);

  document.querySelectorAll(".track-btn").forEach((b) => {
    b.addEventListener("click", () => {
      document.querySelectorAll(".track-btn").forEach((x) => x.classList.remove("active"));
      b.classList.add("active");
      state.track = b.dataset.track;
      renderNav();
    });
  });

  $("search-input").addEventListener("input", renderNav);
  $("tab-learn").addEventListener("click", () => switchView("learn"));
  $("tab-env").addEventListener("click", () => switchView("env"));
  $("btn-run").addEventListener("click", runCode);
  $("btn-reset").addEventListener("click", () => { if (state.active) $("code-editor").value = state.active.code; });
  $("btn-refresh-env").addEventListener("click", loadEnv);
  $("btn-theme").addEventListener("click", () => {
    document.body.classList.toggle("light");
    localStorage.setItem("nf-theme", document.body.classList.contains("light") ? "light" : "dark");
  });
  $("btn-complete").addEventListener("click", () => {
    if (!state.active) return;
    const id = state.active.id;
    const idx = state.progress.completedIds.indexOf(id);
    if (idx === -1) state.progress.completedIds.push(id);
    else state.progress.completedIds.splice(idx, 1);
    $("btn-complete").textContent = idx === -1 ? "Completed ✓" : "Mark Completed";
    saveProgress();
  });

  let t = null;
  $("lesson-notes").addEventListener("input", () => {
    if (!state.active) return;
    state.progress.notes[state.active.id] = $("lesson-notes").value;
    clearTimeout(t);
    t = setTimeout(saveProgress, 400);
  });

  setupVoiceNotes();
  if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});
}

init();
