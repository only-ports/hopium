/** A short word at the bottom of the page, with a way back when there is one. */
class Toasts {
  now = $state.raw<{ text: string; undo?: () => void }>();
  #timer = 0;

  show(text: string, undo?: () => void) {
    clearTimeout(this.#timer);
    this.now = { text, undo };
    this.#timer = window.setTimeout(() => (this.now = undefined), undo ? 8000 : 3000);
  }

  hide() {
    clearTimeout(this.#timer);
    this.now = undefined;
  }
}

export const toasts = new Toasts();
