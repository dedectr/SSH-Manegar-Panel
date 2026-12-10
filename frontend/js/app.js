(() => {
    "use strict";

    const el = {
        form: document.getElementById("conn-form"),
        user: document.getElementById("user"),
        ip: document.getElementById("ip"),
        porta: document.getElementById("porta"),
        password: document.getElementById("password"),
        history: document.getElementById("history"),
        connect: document.getElementById("connect"),
        disconnect: document.getElementById("disconnect"),
        sessionBar: document.getElementById("session-bar"),
        sessionLabel: document.getElementById("session-label"),
        status: document.getElementById("status"),
        statusText: document.getElementById("status-text"),
        sessionInfo: document.getElementById("session-info"),
        terminal: document.getElementById("terminal"),
        stage: document.getElementById("stage"),
        clear: document.getElementById("clear"),
        download: document.getElementById("download"),
        fullscreen: document.getElementById("fullscreen"),
        togglePass: document.getElementById("toggle-pass"),
    };

    const HISTORY_KEY = "panelssh.history";
    const MAX_HISTORY = 8;

    let socket = null;
    let connected = false;
    let connecting = false;

    /* ---------- terminal ---------- */

    // Três temas completos: as variáveis CSS mudam via data-theme e o xterm
    // recebe a paleta equivalente.
    const THEMES = {
        grafite: {
            term: {
                background: "#0a0e14",
                foreground: "#e6edf3",
                cursor: "#4d8df6",
                cursorAccent: "#0a0e14",
                selectionBackground: "rgba(77, 141, 246, 0.30)",
                black: "#0a0e14",
                red: "#f85149",
                green: "#3fb950",
                yellow: "#d29922",
                blue: "#4d8df6",
                magenta: "#bc8cff",
                cyan: "#39c5cf",
                white: "#b1bac4",
                brightBlack: "#6e7681",
                brightRed: "#ff7b72",
                brightGreen: "#56d364",
                brightYellow: "#e3b341",
                brightBlue: "#79b8ff",
                brightMagenta: "#d2a8ff",
                brightCyan: "#56d4dd",
                brightWhite: "#f0f6fc",
            },
        },
        classico: {
            term: {
                background: "#000000",
                foreground: "#c9f7d1",
                cursor: "#33ff66",
                cursorAccent: "#000000",
                selectionBackground: "rgba(51, 255, 102, 0.25)",
                black: "#000000",
                red: "#ff5c5c",
                green: "#33ff66",
                yellow: "#ffd166",
                blue: "#6cb6ff",
                magenta: "#d2a8ff",
                cyan: "#56d4dd",
                white: "#c9f7d1",
                brightBlack: "#5d9168",
                brightRed: "#ff8080",
                brightGreen: "#7dffa1",
                brightYellow: "#ffe599",
                brightBlue: "#9ccbff",
                brightMagenta: "#e3c6ff",
                brightCyan: "#8fe8ee",
                brightWhite: "#eaffee",
            },
        },
        claro: {
            term: {
                background: "#ffffff",
                foreground: "#1c2430",
                cursor: "#2563eb",
                cursorAccent: "#ffffff",
                selectionBackground: "rgba(37, 99, 235, 0.20)",
                black: "#1c2430",
                red: "#cf222e",
                green: "#116329",
                yellow: "#953800",
                blue: "#0969da",
                magenta: "#8250df",
                cyan: "#1b7c83",
                white: "#6e7781",
                brightBlack: "#57606a",
                brightRed: "#a40e26",
                brightGreen: "#1a7f37",
                brightYellow: "#633c01",
                brightBlue: "#218bff",
                brightMagenta: "#a475f9",
                brightCyan: "#3192aa",
                brightWhite: "#8c959f",
            },
        },
    };

    const term = new Terminal({
        cursorBlink: true,
        cursorStyle: "bar",
        fontSize: 14,
        fontFamily: 'ui-monospace, "SFMono-Regular", "Cascadia Mono", "JetBrains Mono", Menlo, Consolas, monospace',
        lineHeight: 1.15,
        scrollback: 10000,
        allowTransparency: false,
        theme: THEMES.grafite.term,
    });

    const fitAddon = new FitAddon.FitAddon();
    term.loadAddon(fitAddon);

    function fit() {
        try {
            fitAddon.fit();
        } catch (_) {
            /* container ainda sem tamanho */
        }
    }

    function aplicarTema(nome, persistir = true) {
        if (!THEMES[nome]) nome = "grafite";

        document.documentElement.dataset.theme = nome;
        term.options.theme = THEMES[nome].term;

        document.querySelectorAll("[data-theme-value]").forEach((botao) => {
            const ativo = botao.dataset.themeValue === nome;
            botao.classList.toggle("is-active", ativo);
            botao.setAttribute("aria-pressed", ativo ? "true" : "false");
        });

        if (persistir) {
            try {
                localStorage.setItem("panelssh.theme", nome);
            } catch (_) {
                /* modo privado */
            }
        }
    }

    window.addEventListener("resize", fit);
    if (window.ResizeObserver) {
        new ResizeObserver(fit).observe(el.stage);
    }

    function escrever(texto) {
        term.write(texto.replace(/\n/g, "\r\n"));
    }

    function bemVindo() {
        return (
            "\x1b[1;36mPanelSSH\x1b[0m \x1b[90m— terminal SSH no navegador\x1b[0m\n\n" +
            "\x1b[90mPreencha usuário, host e porta e clique em Conectar.\n" +
            "Chaves de ~/.ssh e o ssh-agent são usados automaticamente; a senha é opcional.\n" +
            "O host precisa constar em known_hosts.\x1b[0m\n\n"
        );
    }

    // O xterm mede o container no open(); se o layout ainda não tiver altura,
    // ele nasce com 0x0 e não desenha nada. Esperamos o primeiro frame com
    // tamanho real (com um limite de tentativas para não travar).
    let aberto = false;
    let tentativas = 0;

    function abrirTerminal() {
        if (aberto) return;

        if ((!el.terminal.clientWidth || !el.terminal.clientHeight) && tentativas++ < 60) {
            requestAnimationFrame(abrirTerminal);
            return;
        }

        aberto = true;
        term.open(el.terminal);
        fit();
        escrever(bemVindo());
    }

    requestAnimationFrame(abrirTerminal);

    /* ---------- status e formulário ---------- */

    function setStatus(state, texto) {
        el.status.dataset.state = state;
        el.statusText.textContent = texto;
    }

    function setFormEnabled(enabled) {
        [el.user, el.ip, el.porta, el.password, el.history].forEach((campo) => {
            campo.disabled = !enabled;
        });
        el.connect.disabled = !enabled;
    }

    function mostrarSessao(dados) {
        el.form.hidden = true;
        el.sessionBar.hidden = false;
        el.sessionLabel.textContent = `${dados.user}@${dados.ip}:${dados.porta}`;
        el.sessionInfo.textContent = `${dados.user}@${dados.ip}:${dados.porta} · PTY xterm-256color`;
    }

    function mostrarFormulario() {
        el.form.hidden = false;
        el.sessionBar.hidden = true;
        el.sessionInfo.textContent = "sem sessão";
    }

    function markInvalid(input) {
        input.classList.add("invalid");
        input.focus();
        setTimeout(() => input.classList.remove("invalid"), 1600);
    }

    function readConnection() {
        const ip = el.ip.value.trim();
        const user = el.user.value.trim();
        const password = el.password.value;
        const porta = Number(el.porta.value);

        if (!user) {
            markInvalid(el.user);
            return { error: "Informe o usuário SSH." };
        }
        if (!ip) {
            markInvalid(el.ip);
            return { error: "Informe o host ou IP da máquina." };
        }
        if (!Number.isInteger(porta) || porta < 1 || porta > 65535) {
            markInvalid(el.porta);
            return { error: "A porta precisa estar entre 1 e 65535." };
        }

        return { user, ip, password, porta };
    }

    /* ---------- histórico ---------- */

    function lerHistorico() {
        try {
            const lista = JSON.parse(localStorage.getItem(HISTORY_KEY) || "[]");
            return Array.isArray(lista) ? lista : [];
        } catch (_) {
            return [];
        }
    }

    function gravarHistorico(lista) {
        try {
            localStorage.setItem(HISTORY_KEY, JSON.stringify(lista.slice(0, MAX_HISTORY)));
        } catch (_) {
            /* quota ou modo privado */
        }
    }

    function renderizarHistorico() {
        const lista = lerHistorico();
        el.history.innerHTML = "";

        const vazio = document.createElement("option");
        vazio.value = "";
        vazio.textContent = lista.length ? "recentes…" : "sem histórico";
        el.history.appendChild(vazio);

        lista.forEach((item, indice) => {
            const opcao = document.createElement("option");
            opcao.value = String(indice);
            opcao.textContent = `${item.user}@${item.ip}:${item.porta}`;
            el.history.appendChild(opcao);
        });
    }

    function salvarNoHistorico(dados) {
        const lista = lerHistorico().filter(
            (item) => !(item.user === dados.user && item.ip === dados.ip && item.porta === dados.porta)
        );
        lista.unshift({ user: dados.user, ip: dados.ip, porta: dados.porta });
        gravarHistorico(lista);
        renderizarHistorico();
    }

    el.history.addEventListener("change", () => {
        const indice = Number(el.history.value);
        if (!Number.isInteger(indice) || el.history.value === "") return;

        const item = lerHistorico()[indice];
        if (!item) return;

        el.user.value = item.user;
        el.ip.value = item.ip;
        el.porta.value = item.porta;
        el.password.focus();
    });

    /* ---------- conexão ---------- */

    function conectar(evento) {
        evento.preventDefault();
        if (connecting || connected) return;

        const dados = readConnection();
        if (dados.error) {
            setStatus("error", "Faltam dados");
            escrever(`\n\x1b[31m${dados.error}\x1b[0m\n`);
            return;
        }

        salvarNoHistorico(dados);
        abrirSocket(dados);
    }

    function abrirSocket(dados) {
        connecting = true;
        setFormEnabled(false);
        setStatus("busy", "Conectando…");
        escrever(`\n\x1b[90mconectando em ${dados.user}@${dados.ip}:${dados.porta}…\x1b[0m\n`);

        const protocolo = location.protocol === "https:" ? "wss:" : "ws:";
        socket = new WebSocket(`${protocolo}//${location.host}/ws`);
        socket.binaryType = "arraybuffer";

        socket.onopen = () => {
            socket.send(
                JSON.stringify({
                    user: dados.user,
                    ip: dados.ip,
                    porta: dados.porta,
                    password: dados.password,
                    cols: term.cols,
                    rows: term.rows,
                })
            );
        };

        socket.onmessage = (evento) => {
            if (typeof evento.data === "string") {
                let mensagem;
                try {
                    mensagem = JSON.parse(evento.data);
                } catch (_) {
                    return;
                }
                tratarControle(mensagem, dados);
                return;
            }
            term.write(new Uint8Array(evento.data));
        };

        socket.onclose = () => {
            const estavaConectado = connected;
            encerrarEstado();

            if (estavaConectado) {
                escrever("\n\x1b[90m[conexão encerrada]\x1b[0m\n");
            }
        };
    }

    function tratarControle(mensagem, dados) {
        switch (mensagem.type) {
            case "ready":
                connecting = false;
                connected = true;
                term.reset();
                term.focus();
                mostrarSessao(dados);
                setStatus("on", "Conectado");
                fit();
                // O fit pode mudar colunas/linhas: avisa o PTY remoto.
                enviarTamanho();
                break;

            case "error":
                connecting = false;
                setStatus("error", "Falhou");
                escrever(`\n\x1b[31m${mensagem.error || "falha na conexão"}\x1b[0m\n`);
                break;

            case "exit":
                connected = false;
                escrever("\n\x1b[90m[sessão encerrada pelo servidor]\x1b[0m\n");
                break;
        }
    }

    function enviarTamanho() {
        if (socket && socket.readyState === WebSocket.OPEN && connected) {
            socket.send(JSON.stringify({ type: "resize", cols: term.cols, rows: term.rows }));
        }
    }

    function encerrarEstado() {
        connecting = false;
        connected = false;
        socket = null;
        setFormEnabled(true);
        mostrarFormulario();

        if (el.status.dataset.state !== "error") {
            setStatus("idle", "Desconectado");
        }
    }

    function desconectar() {
        if (socket && socket.readyState <= WebSocket.OPEN) {
            socket.close(1000, "usuário desconectou");
        }
    }

    /* ---------- teclado e tela ---------- */

    term.onData((dados) => {
        if (socket && socket.readyState === WebSocket.OPEN && connected) {
            socket.send(new TextEncoder().encode(dados));
        }
    });

    term.onResize(() => enviarTamanho());

    /* ---------- barra inferior ---------- */

    el.clear.addEventListener("click", () => {
        term.clear();
        term.focus();
    });

    el.download.addEventListener("click", () => {
        const buffer = term.buffer.active;
        const linhas = [];
        for (let i = 0; i < buffer.length; i++) {
            linhas.push(buffer.getLine(i).translateToString(true));
        }

        const nome = `panelssh-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-")}.log`;
        const blob = new Blob([linhas.join("\n") + "\n"], { type: "text/plain" });
        const link = document.createElement("a");
        link.href = URL.createObjectURL(blob);
        link.download = nome;
        link.click();
        setTimeout(() => URL.revokeObjectURL(link.href), 1000);
        term.focus();
    });

    el.fullscreen.addEventListener("click", () => {
        if (document.fullscreenElement) {
            document.exitFullscreen();
        } else if (el.stage.requestFullscreen) {
            el.stage.requestFullscreen();
        }
    });

    document.addEventListener("fullscreenchange", () => setTimeout(fit, 80));

    /* ---------- eventos ---------- */

    el.form.addEventListener("submit", conectar);

    document.querySelectorAll("[data-theme-value]").forEach((botao) => {
        botao.addEventListener("click", () => aplicarTema(botao.dataset.themeValue));
    });
    el.disconnect.addEventListener("click", desconectar);

    el.togglePass.addEventListener("click", () => {
        const visivel = el.password.type === "password";
        el.password.type = visivel ? "text" : "password";
        el.togglePass.classList.toggle("is-visible", visivel);
        el.togglePass.setAttribute("aria-label", visivel ? "Ocultar senha" : "Mostrar senha");
        el.togglePass.title = visivel ? "Ocultar senha" : "Mostrar senha";
        el.password.focus();
    });

    window.addEventListener("beforeunload", () => {
        if (socket) socket.close();
    });

    /* ---------- inicialização ---------- */

    renderizarHistorico();

    const temaDaUrl = new URLSearchParams(location.search).get("theme");
    let temaSalvo = null;
    try {
        temaSalvo = localStorage.getItem("panelssh.theme");
    } catch (_) {
        /* modo privado */
    }
    aplicarTema(temaDaUrl || temaSalvo || "grafite");

    const recente = lerHistorico()[0];
    if (recente) {
        el.user.value = recente.user || "";
        el.ip.value = recente.ip || "";
        el.porta.value = recente.porta || 22;
    }

    setTimeout(fit, 50);
    el.user.focus();
})();
