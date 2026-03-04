// File upload handling

class UploadManager {
    constructor() {
        this.dropZone = document.getElementById('drop-zone');
        this.fileInput = document.getElementById('file-input');
        this.browseBtn = document.getElementById('browse-btn');
        this.uploadProgress = document.getElementById('upload-progress');
        this.progressBar = document.getElementById('upload-progress-bar');
        this.uploadStatus = document.getElementById('upload-status');
        this.uploadedFilesList = document.getElementById('uploaded-files-list');

        this.setupEventListeners();
    }

    setupEventListeners() {
        // Drag and drop
        this.dropZone.addEventListener('dragover', (e) => {
            e.preventDefault();
            this.dropZone.classList.add('drag-over');
        });

        this.dropZone.addEventListener('dragleave', () => {
            this.dropZone.classList.remove('drag-over');
        });

        this.dropZone.addEventListener('drop', (e) => {
            e.preventDefault();
            this.dropZone.classList.remove('drag-over');
            const files = Array.from(e.dataTransfer.files);
            this.handleFiles(files);
        });

        // Browse button
        this.browseBtn.addEventListener('click', () => {
            this.fileInput.click();
        });

        this.fileInput.addEventListener('change', (e) => {
            const files = Array.from(e.target.files);
            this.handleFiles(files);
            e.target.value = ''; // Reset input
        });

        // Click on drop zone to browse
        this.dropZone.addEventListener('click', (e) => {
            if (e.target === this.dropZone || e.target.classList.contains('drop-zone-text')) {
                this.fileInput.click();
            }
        });
    }

    async handleFiles(files) {
        for (const file of files) {
            await this.uploadFile(file);
        }
    }

    async uploadFile(file) {
        this.showProgress();
        this.updateProgress(0, `Uploading ${file.name}...`);

        try {
            const result = await apiClient.uploadFile(file, (percent) => {
                this.updateProgress(percent, `Uploading ${file.name}... ${Math.round(percent)}%`);
            });

            this.updateProgress(100, `${file.name} uploaded successfully!`);
            this.addUploadedFile(result);

            // Hide progress after 2 seconds
            setTimeout(() => {
                this.hideProgress();
            }, 2000);

        } catch (error) {
            console.error('Upload error:', error);
            this.updateProgress(0, `Failed to upload ${file.name}`);
            alert(`Upload failed: ${error.message}`);
            this.hideProgress();
        }
    }

    showProgress() {
        this.uploadProgress.style.display = 'block';
    }

    hideProgress() {
        this.uploadProgress.style.display = 'none';
    }

    updateProgress(percent, status) {
        this.progressBar.style.width = `${percent}%`;
        this.uploadStatus.textContent = status;
    }

    addUploadedFile(fileInfo) {
        const li = document.createElement('li');
        li.innerHTML = `
            <div>
                <strong>${fileInfo.name}</strong><br>
                <small>${this.formatFileSize(fileInfo.size)}</small>
            </div>
        `;
        this.uploadedFilesList.appendChild(li);
    }

    formatFileSize(bytes) {
        if (bytes === 0) return '0 Bytes';
        const k = 1024;
        const sizes = ['Bytes', 'KB', 'MB', 'GB'];
        const i = Math.floor(Math.log(bytes) / Math.log(k));
        return Math.round(bytes / Math.pow(k, i) * 100) / 100 + ' ' + sizes[i];
    }
}

let uploadManager;
