// Main application

class App {
    constructor() {
        this.sessionStatus = document.getElementById('session-status');
        this.outputFilesList = document.getElementById('output-files-list');
        this.emptyOutput = document.getElementById('empty-output');
    }

    initTheme() {
        const saved = localStorage.getItem('grep-bot-theme');
        if (saved) {
            document.documentElement.setAttribute('data-theme', saved);
        }
        this.updateThemeButton();

        document.getElementById('theme-toggle').addEventListener('click', () => this.toggleTheme());

        // React to system preference changes when no manual override
        window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
            if (!localStorage.getItem('grep-bot-theme')) {
                this.updateThemeButton();
            }
        });
    }

    toggleTheme() {
        const isDark = this.isDarkMode();
        const newTheme = isDark ? 'light' : 'dark';
        document.documentElement.setAttribute('data-theme', newTheme);
        localStorage.setItem('grep-bot-theme', newTheme);
        this.updateThemeButton();
    }

    updateThemeButton() {
        const btn = document.getElementById('theme-toggle');
        if (!btn) return;
        const dark = this.isDarkMode();
        btn.textContent = dark ? '☀' : '🌙';
        btn.title = dark ? 'Switch to light mode' : 'Switch to dark mode';
    }

    isDarkMode() {
        const forced = document.documentElement.getAttribute('data-theme');
        if (forced === 'dark') return true;
        if (forced === 'light') return false;
        return window.matchMedia('(prefers-color-scheme: dark)').matches;
    }

    async init() {
        this.initTheme();

        try {
            this.updateStatus('Creating session...', 'loading');

            const session = await apiClient.createSession();
            console.log('Session created:', session);

            this.updateStatus(`Session: ${session.session_id.substring(0, 8)}...`, 'success');

            // Initialize managers
            window.uploadManager = uploadManager = new UploadManager();
            window.chatManager = chatManager = new ChatManager();

            // Connect WebSocket
            chatManager.connectWebSocket();

            // Add welcome messages
            chatManager.addAssistantMessage('Upload your files and ask me to analyze them. I can grep for patterns, count lines, extract fields, sort data, and more.');

            // Console welcome
            const consoleOutput = document.getElementById('console-output');
            consoleOutput.innerHTML = '<div class="console-welcome">Command output will appear here</div>';

        } catch (error) {
            console.error('Initialization error:', error);
            this.updateStatus('Failed to initialize', 'error');
            alert('Failed to start application. Please refresh the page.');
        }
    }

    updateStatus(text, type = 'info') {
        this.sessionStatus.textContent = text;
        this.sessionStatus.className = type;
    }

    async loadOutputFiles() {
        try {
            const data = await apiClient.listFiles('outputs');
            const files = data.files || [];

            this.outputFilesList.innerHTML = '';

            if (files.length === 0) {
                this.emptyOutput.style.display = 'block';
            } else {
                this.emptyOutput.style.display = 'none';

                files.forEach(file => {
                    const li = document.createElement('li');
                    li.innerHTML = `
                        <span>${file.name}</span>
                        <a href="${apiClient.getDownloadUrl(file.name, 'outputs')}"
                           class="btn btn-success"
                           download="${file.name}">DL</a>
                    `;
                    this.outputFilesList.appendChild(li);
                });
            }
        } catch (error) {
            console.error('Failed to load output files:', error);
        }
    }

    formatFileSize(bytes) {
        if (bytes === 0) return '0 B';
        const k = 1024;
        const sizes = ['B', 'KB', 'MB', 'GB'];
        const i = Math.floor(Math.log(bytes) / Math.log(k));
        return Math.round(bytes / Math.pow(k, i) * 100) / 100 + ' ' + sizes[i];
    }
}

// Initialize app when DOM is ready
let app;
document.addEventListener('DOMContentLoaded', () => {
    app = new App();
    window.app = app;
    app.init();
});
