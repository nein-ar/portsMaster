// a static page cant know how long ago something was: the clock of the reader says it, and the stamp becomes a tooltip
(() => {
	const units = [[31536000, "y"], [2592000, "mo"], [86400, "d"], [3600, "h"], [60, "m"], [1, "s"]];
	const tell = () => {
		for (const t of document.querySelectorAll("time.stamp")) {
			const s = (Date.now() - Date.parse(t.dateTime)) / 1000;
			if (s < 0) continue;
			const [n, unit] = units.find(([n]) => s >= n) || units[units.length - 1];
			t.title ||= t.textContent;
			t.textContent = `${Math.floor(s / n)}${unit} ago`;
			t.closest("td")?.classList.toggle("updated-recent", s < 86400);
		}
	};
	for (const c of document.querySelectorAll(".stamp-colon")) c.remove();
	tell();
	setInterval(tell, 1000);
})();
