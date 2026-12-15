// Each take owns its stream, including permission requests that resolve after navigation.
export class Take {
  private recorder?: MediaRecorder;
  private stream?: MediaStream;
  private disposed = false;

  async start(ready: (clip: Blob) => void, failed: () => void): Promise<void> {
    try {
      this.stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      if (this.disposed) return this.release();
      const recorder = this.recorder = new MediaRecorder(this.stream);
      const chunks: Blob[] = [];
      recorder.ondataavailable = ({ data }) => { if (data.size) chunks.push(data); };
      recorder.onerror = () => {
        if (!this.disposed) {
          this.dispose();
          failed();
        }
      };
      recorder.onstop = () => {
        this.release();
        if (this.disposed) return;
        if (!chunks.length) return failed();
        ready(new Blob(chunks, { type: chunks[0].type || recorder.mimeType }));
      };
      recorder.start();
    } catch {
      this.release();
      if (!this.disposed) failed();
    }
  }

  stop(): void {
    if (this.recorder?.state === 'recording') this.recorder.stop();
    this.release();
  }

  dispose(): void {
    this.disposed = true;
    this.stop();
  }

  private release(): void {
    this.stream?.getTracks().forEach(track => track.stop());
    this.stream = undefined;
  }
}
