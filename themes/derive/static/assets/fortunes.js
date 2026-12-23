// one of the lines of fortunes.txt, where the page has a place for it
(() => {
	const place = document.getElementById("fortune-text");
	if (!place) return;
	fetch(new URL("fortunes.txt", document.currentScript.src))
		.then(response => response.ok ? response.text() : "")
		.then(text => {
			const lines = text.split("!---").map(line => line.trim()).filter(Boolean);
			if (lines.length) place.textContent = lines[Math.floor(Math.random() * lines.length)];
		});
})();
