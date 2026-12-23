// narrows and orders the rows of the build matrix
(() => {
	const table = document.querySelector("table.matrix");
	if (!table) return;
	const body = table.tBodies[0];
	const rows = [...body.rows];
	const [name, state, target, order] = ["matrix-name", "matrix-state", "matrix-target", "matrix-order"]
		.map(id => document.getElementById(id));
	const count = document.getElementById("matrix-count");
	const by = {
		name: (a, b) => a.dataset.name.localeCompare(b.dataset.name),
		time: (a, b) => b.dataset.time - a.dataset.time,
		size: (a, b) => b.dataset.size - a.dataset.size,
	};

	const has = row => {
		if (!state.value) return true;
		const cells = [...row.querySelectorAll(".cell")];
		const asked = target.value ? [cells[target.value]] : cells;
		return asked.some(cell => cell.dataset.state.split(" ").includes(state.value));
	};

	const apply = () => {
		const part = name.value.trim().toLowerCase();
		for (const row of rows) row.hidden = !row.dataset.name.toLowerCase().includes(part) || !has(row);
		body.append(...rows.slice().sort(by[order.value]));
		count.textContent = `${rows.filter(row => !row.hidden).length} of ${rows.length}`;
	};

	name.addEventListener("input", apply);
	for (const select of [state, target, order]) select.addEventListener("change", apply);
	name.closest(".filter-bar").hidden = false;
	apply();
})();
