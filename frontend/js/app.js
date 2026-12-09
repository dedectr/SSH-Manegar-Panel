(() => {
    "use strict";

    const el = {
        ip: document.getElementById("ip"),
        porta: document.getElementById("porta"),
        user: document.getElementById("user"),
        password: document.getElementById("password"),
        command: document.getElementById("command"),
        output: document.getElementById("output"),
        cmdForm: document.getElementById("cmd-form"),
        connForm: document.getElementById("conn-form"),
        runBtn: document.getElementById("run-btn"),
        clear: document.getElementById("clear"),
        endSession: document.getElementById("end-session"),
        sessionBadge: document.getElementById("session-badge"),
        togglePass: document.getElementById("toggle-pass"),
        status: document.getElementById("status"),
        statusText: document.getElementById("status-text"),
    };

    const STORAGE_KEY = "panelssh.conn";
    const history = [];
    let historyIndex = -1;
    let busy = false;

    /* ---------- utilidades ---------- */

    function setStatus(state, text) {
        el.status.dataset.state = state;
        el.statusText.textContent = text;
    }

    function scrollToBottom() {
        el.output.scrollTop = el.output.scrollHeight;
    }

    function print(text, kind = "out") {
        const line = document.createElement("div");
        line.className = `line ${kind}`;
        line.textContent = text;
        el.output.appendChild(line);
        scrollToBottom();
    }

    // Estado da sessão persistente exibido no cabeçalho do terminal.
    function setSession(host, state) {
        el.sessionBadge.dataset.state = state ? "on" : "off";
        el.sessionBadge.textContent = state ? `sessão: ${host}` : "sessão: —";
        el.sessionBadge.title = state
            ? `Shell viva em ${host}; os comandos seguintes rodam nela.`
            : "Sessão SSH persistente por usuário/host/porta";
    }

    function markInvalid(input) {
        input.classList.add("invalid");
        input.focus();
        setTimeout(() => input.classList.remove("invalid"), 1600);
    }

    /* ---------- persistência das credenciais não sensíveis ---------- */

    function loadConnection() {
        try {
            const saved = JSON.parse(localStorage.getItem(STORAGE_KEY) || "null");
            if (!saved) return;
            el.ip.value = saved.ip || "";
            el.user.value = saved.user || "";
            el.porta.value = saved.porta || 22;
        } catch (_) {
            /* ignora storage inválido */
        }
    }

    function saveConnection() {
        try {
            localStorage.setItem(
                STORAGE_KEY,
                JSON.stringify({
                    ip: el.ip.value.trim(),
                    user: el.user.value.trim(),
                    porta: el.porta.value,
                })
            );
        } catch (_) {
            /* ignora quota/privacidade */
        }
    }

    /* ---------- validação ---------- */

    function readConnection() {
        const ip = el.ip.value.trim();
        const user = el.user.value.trim();
        const password = el.password.value;
        const porta = Number(el.porta.value);
        const command = el.command.value.trim();

        if (!ip) {
            markInvalid(el.ip);
            return { error: "Informe o host ou IP da máquina." };
        }
        if (!user) {
            markInvalid(el.user);
            return { error: "Informe o usuário SSH." };
        }
        if (!Number.isInteger(porta) || porta < 1 || porta > 65535) {
            markInvalid(el.porta);
            return { error: "A porta precisa estar entre 1 e 65535." };
        }
        if (!command) {
            markInvalid(el.command);
            return { error: "Digite um comando para executar." };
        }

        return { ip, user, password, porta, command };
    }

    /* ---------- execução ---------- */

    async function run() {
        if (busy) return;

        const conn = readConnection();
        if (conn.error) {
            setStatus("error", "Faltam dados");
            print(`⚠ ${conn.error}`, "err");
            return;
        }

        saveConnection();
        history.push(conn.command);
        historyIndex = history.length;

        print(`${conn.user}@${conn.ip}:~$ ${conn.command}`, "cmd");

        busy = true;
        el.runBtn.disabled = true;
        el.runBtn.classList.add("is-busy");
        el.cmdForm.querySelector("input").disabled = true;
        setStatus("busy", "Executando…");

        const startedAt = performance.now();

        try {
            const response = await fetch("/cmd", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({
                    user: conn.user,
                    ip: conn.ip,
                    password: conn.password,
                    porta: conn.porta,
                    COMMAND: conn.command,
                }),
            });

            let data = {};
            try {
                data = await response.json();
            } catch (_) {
                /* resposta sem JSON */
            }

            const elapsed = Math.round(performance.now() - startedAt);

            if (!response.ok) {
                print(`✖ ${data.error || `Falha na requisição (HTTP ${response.status})`}`, "err");
                if (data.json) {
                    print(`formato esperado: ${data.json}`, "muted");
                }
                setStatus("error", "Falhou");
                return;
            }

            const output = (data.COMMAND ?? "").replace(/\s+$/, "");
            print(output.length ? output : "(sem saída)", "out");

            const code = Number.isInteger(data.exit_code) ? data.exit_code : 0;
            const alvo = `${conn.user}@${conn.ip}:${conn.porta}`;
            setSession(alvo, true);

            if (code === 0) {
                print(`✓ concluído em ${elapsed} ms`, "ok");
                setStatus("done", "Concluído");
            } else {
                print(`✖ saiu com código ${code} em ${elapsed} ms`, "err");
                setStatus("error", `Código ${code}`);
            }
        } catch (error) {
            print(`✖ Não foi possível contatar a API: ${error.message}`, "err");
            print("Verifique se o servidor está rodando em https://localhost:9071", "muted");
            setStatus("error", "Sem conexão");
        } finally {
            busy = false;
            el.runBtn.disabled = false;
            el.runBtn.classList.remove("is-busy");
            el.cmdForm.querySelector("input").disabled = false;
            el.command.focus();
            el.command.select();
        }
    }

    /* ---------- eventos ---------- */

    el.connForm.addEventListener("submit", (event) => event.preventDefault());

    el.cmdForm.addEventListener("submit", (event) => {
        event.preventDefault();
        run();
    });

    document.addEventListener("keydown", (event) => {
        if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
            event.preventDefault();
            run();
        }
    });

    el.command.addEventListener("keydown", (event) => {
        if (event.key === "ArrowUp") {
            event.preventDefault();
            if (!history.length) return;
            historyIndex = Math.max(0, historyIndex - 1);
            el.command.value = history[historyIndex] || "";
            el.command.setSelectionRange(el.command.value.length, el.command.value.length);
        }

        if (event.key === "ArrowDown") {
            event.preventDefault();
            if (!history.length) return;
            historyIndex = Math.min(history.length, historyIndex + 1);
            el.command.value = history[historyIndex] || "";
            el.command.setSelectionRange(el.command.value.length, el.command.value.length);
        }
    });

    el.clear.addEventListener("click", () => {
        el.output.innerHTML = "";
        print("Terminal limpo. Pronto para um novo comando.", "muted");
        el.command.focus();
    });

    el.endSession.addEventListener("click", async () => {
        const ip = el.ip.value.trim();
        const user = el.user.value.trim();
        const porta = Number(el.porta.value);
        const alvo = `${user}@${ip}:${porta}`;

        if (!ip || !user) {
            print("⚠ Preencha host e usuário para encerrar a sessão.", "err");
            return;
        }

        try {
            const response = await fetch("/session", {
                method: "DELETE",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ user, ip, porta }),
            });
            if (!response.ok) throw new Error(`HTTP ${response.status}`);

            setSession(alvo, false);
            print(`sessão encerrada: ${alvo}`, "muted");
            setStatus("idle", "Pronto");
        } catch (error) {
            print(`✖ Não foi possível encerrar a sessão: ${error.message}`, "err");
            setStatus("error", "Falhou");
        }
    });

    el.togglePass.addEventListener("click", () => {
        const visible = el.togglePass.classList.toggle("is-visible");
        el.password.type = visible ? "text" : "password";
        el.togglePass.setAttribute("aria-label", visible ? "Ocultar senha" : "Mostrar senha");
        el.togglePass.title = visible ? "Ocultar senha" : "Mostrar senha";
        el.password.focus();
    });

    [el.ip, el.user, el.porta].forEach((input) => {
        input.addEventListener("change", saveConnection);
    });

    /* ---------- inicialização ---------- */

    loadConnection();
    el.command.focus();
})();
