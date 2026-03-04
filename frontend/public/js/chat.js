// Chat, Console, and WebSocket handling

class ChatManager {
    constructor() {
        this.chatMessages = document.getElementById('chat-messages');
        this.chatInput = document.getElementById('chat-input');
        this.sendBtn = document.getElementById('send-btn');
        this.consoleOutput = document.getElementById('console-output');
        this.ws = null;
        this.commandOutputLines = [];
        this.currentConsoleEntry = null;

        this.setupEventListeners();
    }

    setupEventListeners() {
        this.sendBtn.addEventListener('click', () => {
            this.sendMessage();
        });

        this.chatInput.addEventListener('keypress', (e) => {
            if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                this.sendMessage();
            }
        });
    }

    connectWebSocket() {
        const wsUrl = apiClient.getWebSocketUrl();
        console.log('Connecting to WebSocket:', wsUrl);

        this.ws = new WebSocket(wsUrl);

        this.ws.onopen = () => {
            console.log('WebSocket connected');
        };

        this.ws.onmessage = (event) => {
            try {
                const message = JSON.parse(event.data);
                this.handleWebSocketMessage(message);
            } catch (error) {
                console.error('Failed to parse WebSocket message:', error);
            }
        };

        this.ws.onerror = (error) => {
            console.error('WebSocket error:', error);
        };

        this.ws.onclose = () => {
            console.log('WebSocket closed');
            setTimeout(() => {
                if (apiClient.sessionId) {
                    this.connectWebSocket();
                }
            }, 3000);
        };
    }

    handleWebSocketMessage(message) {
        console.log('WebSocket message:', message);

        switch (message.type) {
            case 'connected':
                break;

            case 'llm_response':
                if (message.data && message.data.chunk) {
                    this.appendToLastMessage(message.data.chunk);
                }
                break;

            case 'command_executing':
                if (message.data) {
                    this.commandOutputLines = [];
                    this.addConsoleCommand(message.data.command);
                }
                break;

            case 'command_output':
                if (message.data && message.data.line) {
                    this.commandOutputLines.push(message.data.line);
                    this.updateConsoleOutput();
                }
                break;

            case 'command_invalid':
                if (message.error) {
                    this.addErrorMessage(`Invalid command: ${message.error}`);
                } else if (message.message) {
                    this.addSystemMessage(message.message);
                }
                break;

            case 'execution_complete':
                this.handleExecutionComplete(message.data);
                break;

            case 'execution_failed':
                this.handleExecutionFailed(message.error, message.message);
                break;

            case 'error':
                this.addErrorMessage(message.error || message.message);
                break;

            default:
                console.log('Unknown message type:', message.type);
        }
    }

    async sendMessage() {
        const message = this.chatInput.value.trim();
        if (!message) return;

        this.chatInput.value = '';
        this.addUserMessage(message);
        this.sendBtn.disabled = true;

        try {
            this.addAssistantMessage('');
            await apiClient.sendChatMessage(message);
        } catch (error) {
            console.error('Chat error:', error);
            this.addErrorMessage(`Failed to send message: ${error.message}`);
        } finally {
            this.sendBtn.disabled = false;
        }
    }

    // --- Chat messages ---

    addUserMessage(text) {
        const div = document.createElement('div');
        div.className = 'message user';
        div.textContent = text;
        this.chatMessages.appendChild(div);
        this.scrollChatToBottom();
    }

    addAssistantMessage(text) {
        const div = document.createElement('div');
        div.className = 'message assistant';
        div.textContent = text;
        this.chatMessages.appendChild(div);
        this.scrollChatToBottom();
        return div;
    }

    appendToLastMessage(text) {
        const messages = this.chatMessages.querySelectorAll('.message.assistant');
        if (messages.length > 0) {
            const lastMessage = messages[messages.length - 1];
            lastMessage.textContent += text;
            this.scrollChatToBottom();
        }
    }

    addSystemMessage(text) {
        const div = document.createElement('div');
        div.className = 'message system';
        div.textContent = text;
        this.chatMessages.appendChild(div);
        this.scrollChatToBottom();
    }

    addErrorMessage(text) {
        const div = document.createElement('div');
        div.className = 'message error';
        div.textContent = text;
        this.chatMessages.appendChild(div);
        this.scrollChatToBottom();
    }

    scrollChatToBottom() {
        this.chatMessages.scrollTop = this.chatMessages.scrollHeight;
    }

    // --- Console ---

    addConsoleCommand(command) {
        // Remove welcome message if present
        const welcome = this.consoleOutput.querySelector('.console-welcome');
        if (welcome) welcome.remove();

        const entry = document.createElement('div');
        entry.className = 'console-entry';

        const cmdDiv = document.createElement('div');
        cmdDiv.className = 'console-command';
        cmdDiv.textContent = command;

        const statusDiv = document.createElement('div');
        statusDiv.className = 'console-status';
        statusDiv.textContent = 'Running...';

        const resultDiv = document.createElement('div');
        resultDiv.className = 'console-result';
        resultDiv.style.display = 'none';

        entry.appendChild(cmdDiv);
        entry.appendChild(statusDiv);
        entry.appendChild(resultDiv);

        this.consoleOutput.appendChild(entry);
        this.currentConsoleEntry = { entry, statusDiv, resultDiv };
        this.scrollConsoleToBottom();
    }

    updateConsoleOutput() {
        if (this.currentConsoleEntry) {
            const { resultDiv } = this.currentConsoleEntry;
            resultDiv.style.display = 'block';
            resultDiv.textContent = this.commandOutputLines.join('\n');
            this.scrollConsoleToBottom();
        }
    }

    handleExecutionComplete(data) {
        if (this.currentConsoleEntry) {
            const { statusDiv, resultDiv } = this.currentConsoleEntry;

            // Show final output
            if (data && data.output && data.output.trim()) {
                resultDiv.style.display = 'block';
                resultDiv.textContent = data.output;
            } else if (!resultDiv.textContent.trim()) {
                resultDiv.style.display = 'block';
                resultDiv.className = 'console-result no-output';
                resultDiv.textContent = '(no output)';
            }

            // Update status
            const exitCode = data ? (data.exit_code || 0) : 0;
            if (exitCode === 0) {
                statusDiv.className = 'console-status success';
                statusDiv.textContent = 'Done';
            } else {
                statusDiv.className = 'console-status success';
                statusDiv.textContent = `Done (exit code ${exitCode})`;
            }

            this.currentConsoleEntry = null;
        }

        // Refresh output files list
        if (window.app) {
            window.app.loadOutputFiles();
        }

        this.scrollConsoleToBottom();
    }

    handleExecutionFailed(error, output) {
        if (this.currentConsoleEntry) {
            const { statusDiv, resultDiv } = this.currentConsoleEntry;

            statusDiv.className = 'console-status fail';
            statusDiv.textContent = `Failed: ${error}`;

            if (output) {
                resultDiv.style.display = 'block';
                resultDiv.className = 'console-result error';
                resultDiv.textContent = output;
            }

            this.currentConsoleEntry = null;
        }

        this.scrollConsoleToBottom();
    }

    scrollConsoleToBottom() {
        this.consoleOutput.scrollTop = this.consoleOutput.scrollHeight;
    }

    escapeHtml(text) {
        const div = document.createElement('div');
        div.textContent = text;
        return div.innerHTML;
    }
}

let chatManager;
