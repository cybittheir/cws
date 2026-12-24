(() => {
  const collator = new Intl.Collator("ru", { numeric: true, sensitivity: "base" });
  const naturalOrderNames = new Set([
    "year",
    "start_time",
    "end_time",
    "recurrence_month",
    "recurrence_weekday",
    "recurrence_nth",
    "remind_days_before",
    "week_start",
  ]);

  function sortSelectOptions(select) {
    if (!select || select.multiple || select.options.length < 2) return;
    if (select.dataset.naturalOrder !== undefined) return;
    const name = select.getAttribute("name") || "";
    if (naturalOrderNames.has(name)) return;

    const selectedValue = select.value;
    const options = [...select.options];
    const fixed = [];
    const sortable = [];

    options.forEach((option, index) => {
      const placeholder =
        option.hasAttribute("data-sort-keep") ||
        option.value === "" ||
        (index === 0 && (option.value === "0" || option.disabled));
      if (placeholder) fixed.push(option);
      else sortable.push(option);
    });

    sortable.sort((left, right) => {
      const byText = collator.compare(
        left.textContent.trim(),
        right.textContent.trim(),
      );
      return byText || collator.compare(left.value, right.value);
    });

    for (const option of [...fixed, ...sortable]) {
      select.appendChild(option);
    }
    select.value = selectedValue;
  }

  function sortAllSelects() {
    document.querySelectorAll("select").forEach(sortSelectOptions);
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", sortAllSelects);
  } else {
    sortAllSelects();
  }
})();

(() => {
  const selection = document.querySelector(".selection");
  const people = [...document.querySelectorAll(".person")];
  const count = document.getElementById("count");
  const mailingForm = document.getElementById("mailing-form");
  const mailingRecipients = document.getElementById("mailing-recipients");
  const printForm = document.getElementById("print-form");
  const printRecipients = document.getElementById("print-recipients");

  const allIDs = (selection?.dataset.allIds || "")
    .split(",")
    .map((id) => id.trim())
    .filter(Boolean);
  const storageKey = selection?.dataset.storageKey || "";
  const selected = new Set();

  if (storageKey) {
    try {
      const stored = JSON.parse(sessionStorage.getItem(storageKey) || "[]");
      stored.forEach((id) => selected.add(String(id)));
    } catch (error) {
      // Storage can be unavailable or contain old data; start with an empty set.
    }
  }

  function save() {
    if (!storageKey) {
      return;
    }

    try {
      sessionStorage.setItem(storageKey, JSON.stringify([...selected]));
    } catch (error) {
      // Selection still works for the current page without storage.
    }
  }

  function selectedInGroup(groupID) {
    return [...document.querySelectorAll(`[data-group-row="${groupID}"]`)];
  }

  function draw() {
    people.forEach((checkbox) => {
      const id = checkbox.closest("tr").dataset.id;
      checkbox.checked = selected.has(id);
    });

    document.querySelectorAll("input.group-toggle[data-group]").forEach((toggle) => {
      const rows = selectedInGroup(toggle.dataset.group);
      toggle.checked = rows.length > 0 && rows.every((row) => selected.has(row.dataset.id));
    });

    if (count) {
      count.textContent = `Выбрано: ${selected.size}`;
    }

    if (mailingForm) {
      mailingForm.hidden = selected.size < 2;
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
      save();
      draw();
    });
  });

  document.querySelectorAll("[data-group]").forEach((control) => {
    control.addEventListener("click", () => {
      const groupID = control.dataset.group;
      const shouldSelect = control.matches("input") ? control.checked : true;

      selectedInGroup(groupID).forEach((row) => {
        if (shouldSelect) {
          selected.add(row.dataset.id);
        } else {
          selected.delete(row.dataset.id);
        }
      });

      save();
      draw();
    });
  });

  const selectAll = document.getElementById("select-all");
  if (selectAll) {
    selectAll.addEventListener("click", () => {
      allIDs.forEach((id) => selected.add(id));
      save();
      draw();
    });
  }

  const selectNone = document.getElementById("select-none");
  if (selectNone) {
    selectNone.addEventListener("click", () => {
      selected.clear();
      save();
      draw();
    });
  }

  if (mailingForm && mailingRecipients) {
    mailingForm.addEventListener("submit", (event) => {
      if (selected.size < 2) {
        event.preventDefault();
        window.alert("Выберите хотя бы двух сотрудников для рассылки.");
        return;
      }

      mailingRecipients.innerHTML = "";
      selected.forEach((id) => {
        const input = document.createElement("input");
        input.type = "hidden";
        input.name = "employee_ids";
        input.value = id;
        mailingRecipients.appendChild(input);
      });
    });
  }

  if (printForm && printRecipients) {
    printForm.addEventListener("submit", (event) => {
      if (selected.size < 1) {
        event.preventDefault();
        window.alert("Выберите хотя бы одного сотрудника для печати.");
        return;
      }

      printRecipients.innerHTML = "";
      selected.forEach((id) => {
        const input = document.createElement("input");
        input.type = "hidden";
        input.name = "employee_ids";
        input.value = id;
        printRecipients.appendChild(input);
      });
    });
  }

  draw();
})();
