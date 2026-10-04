(() => {
  const selected = new Set();
  const people = [...document.querySelectorAll(".person")];
  const count = document.getElementById("count");

  function draw() {
    people.forEach((checkbox) => {
      checkbox.checked = selected.has(checkbox.closest("tr").dataset.id);
    });

    if (count) {
      count.textContent = `Выбрано: ${selected.size}`;
    }
  }

  people.forEach((checkbox) => {
    checkbox.addEventListener("change", (event) => {
      const id = event.target.closest("tr").dataset.id;
      if (event.target.checked) {
        selected.add(id);
      } else {
        selected.delete(id);
      }
      draw();
    });
  });

  document.querySelectorAll("[data-group]").forEach((control) => {
    control.addEventListener("click", () => {
      const groupID = control.dataset.group;
      const rows = [...document.querySelectorAll(`[data-group-row="${groupID}"]`)];
      const shouldSelect = control.matches("input") ? control.checked : true;

      rows.forEach((row) => {
        const id = row.dataset.id;
        if (shouldSelect) {
          selected.add(id);
        } else {
          selected.delete(id);
        }
      });

      draw();
    });
  });

  draw();
})();
