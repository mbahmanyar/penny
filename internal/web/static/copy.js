// Shows a working copy button next to a set-password link. Without this script
// the link can still be selected and copied by hand.
document.querySelectorAll("button[data-copy]").forEach((button) => {
  const input = document.getElementById(button.dataset.copy);
  const status = document.getElementById(button.dataset.status);
  button.hidden = false;
  button.addEventListener("click", async () => {
    let copied = false;
    try {
      await navigator.clipboard.writeText(input.value);
      copied = true;
    } catch {
      // The clipboard API needs HTTPS or localhost.
      input.focus();
      input.select();
      copied = document.execCommand("copy");
    }
    status.textContent = copied ? "Copied." : "Press Ctrl+C or Cmd+C to copy.";
  });
});
