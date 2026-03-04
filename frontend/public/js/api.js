// API client for backend communication

const API_BASE = window.location.origin + '/api';

class APIClient {
    constructor() {
        this.sessionId = null;
    }

    async createSession() {
        const response = await fetch(`${API_BASE}/sessions`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' }
        });

        if (!response.ok) {
            throw new Error('Failed to create session');
        }

        const data = await response.json();
        this.sessionId = data.session_id;
        localStorage.setItem('grep_session_id', this.sessionId);
        return data;
    }

    async uploadFile(file, onProgress) {
        if (!this.sessionId) {
            throw new Error('No active session');
        }

        const formData = new FormData();
        formData.append('file', file);

        return new Promise((resolve, reject) => {
            const xhr = new XMLHttpRequest();

            xhr.upload.addEventListener('progress', (e) => {
                if (e.lengthComputable && onProgress) {
                    const percent = (e.loaded / e.total) * 100;
                    onProgress(percent);
                }
            });

            xhr.addEventListener('load', () => {
                if (xhr.status === 200) {
                    resolve(JSON.parse(xhr.responseText));
                } else {
                    reject(new Error(xhr.responseText));
                }
            });

            xhr.addEventListener('error', () => {
                reject(new Error('Upload failed'));
            });

            xhr.open('POST', `${API_BASE}/sessions/${this.sessionId}/upload`);
            xhr.send(formData);
        });
    }

    async listFiles(type = 'uploads') {
        if (!this.sessionId) {
            throw new Error('No active session');
        }

        const response = await fetch(
            `${API_BASE}/sessions/${this.sessionId}/files?type=${type}`
        );

        if (!response.ok) {
            throw new Error('Failed to list files');
        }

        return await response.json();
    }

    async sendChatMessage(message) {
        if (!this.sessionId) {
            throw new Error('No active session');
        }

        const response = await fetch(
            `${API_BASE}/sessions/${this.sessionId}/chat`,
            {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ message })
            }
        );

        if (!response.ok) {
            throw new Error('Failed to send message');
        }

        return await response.json();
    }

    getDownloadUrl(filename, type = 'outputs') {
        if (!this.sessionId) {
            throw new Error('No active session');
        }

        return `${API_BASE}/sessions/${this.sessionId}/download/${filename}?type=${type}`;
    }

    getWebSocketUrl() {
        const wsProtocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
        return `${wsProtocol}//${window.location.host}/ws?session=${this.sessionId}`;
    }
}

const apiClient = new APIClient();
