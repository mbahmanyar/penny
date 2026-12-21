// Suggests tags for the last one being typed. The browser compares suggestions
// with the whole field, so the tags before it are put in front of each one.
// Without this script, only the first tag gets suggestions.
const field = document.querySelector("input[list='tag-list']");
if (field) {
  const list = document.getElementById("tag-list");
  const known = [...list.options].map((option) => option.value);
  field.addEventListener("input", () => {
    const end = field.value.lastIndexOf(",") + 1;
    const before = field.value.slice(0, end);
    const used = before.split(",").map((tag) => tag.trim().toLowerCase());
    list.replaceChildren(
      ...known.filter((tag) => !used.includes(tag)).map((tag) => {
        const option = document.createElement("option");
        option.value = before ? `${before} ${tag}` : tag;
        return option;
      }),
    );
  });
}
