// Makes every button with data-copy copy that text. There is one listener for
// the whole page, so buttons that htmx adds later work as well. Without this
// script the buttons stay hidden, and the text can be copied by hand. A button
// may name what it copies with data-copy-name, so that the message says that
// word instead of repeating the text.
document.documentElement.classList.add("js");

async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    // The clipboard API needs HTTPS or localhost.
    const area = document.createElement("textarea");
    area.value = text;
    document.body.append(area);
    area.select();
    const copied = document.execCommand("copy");
    area.remove();
    return copied;
  }
}

document.addEventListener("click", async (event) => {
  const button = event.target.closest("button[data-copy]");
  if (!button) return;
  const copied = await copyText(button.dataset.copy);
  button.focus();
  // The message below can be out of sight in a long list.
  button.dataset.label ??= button.textContent;
  button.textContent = copied ? "Copied" : "Not copied";
  clearTimeout(button.timer);
  button.timer = setTimeout(() => { button.textContent = button.dataset.label; }, 2000);
  const name = button.dataset.copyName;
  document.getElementById("copy-status").textContent = copied
    ? (name ? `Copied the ${name}.` : `Copied ${button.dataset.copy}`)
    : `Copying did not work. Select the ${name || "address"} and copy it by hand.`;
});
