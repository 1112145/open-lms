import { errorText } from './api.ts';

/** Runs one request at a time and keeps its error message for the page. */
export class Action {
  busy = $state(false);
  error = $state('');

  async run(work: () => Promise<void>): Promise<boolean> {
    if (this.busy) return false;
    this.busy = true;
    this.error = '';
    try {
      await work();
      return true;
    } catch (err) {
      this.error = errorText(err);
      return false;
    } finally {
      this.busy = false;
    }
  }
}
