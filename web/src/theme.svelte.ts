// The first visit follows the system, a choice is remembered in this browser.
type Name = "light" | "dark";
export type Choice = Name | "system";

const system = matchMedia("(prefers-color-scheme: dark)");

class Theme {
  choice = $state<Choice>((localStorage.getItem("theme") as Name | null) ?? "system");
  #system = $state(system.matches);
  readonly name: Name = $derived(this.choice !== "system" ? this.choice : this.#system ? "dark" : "light");

  constructor() {
    system.addEventListener("change", () => {
      this.#system = system.matches;
      this.#show();
    });
  }

  choose(choice: Choice) {
    this.choice = choice;
    if (choice === "system") localStorage.removeItem("theme");
    else localStorage.setItem("theme", choice);
    this.#show();
  }

  #show() {
    document.documentElement.dataset.theme = this.name;
  }
}

export const theme = new Theme();
