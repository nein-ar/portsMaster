// the build log in a terminal, for its colours and control sequences
document.addEventListener("DOMContentLoaded", () => {
	const place = document.getElementById("viewer-term");
	if (!place) return;
	const { content } = JSON.parse(document.getElementById("embedded-content").textContent);
	new MicroVT(place, 80, 24, { bg: "#000", fg: "#c8cdd8" })
		.write(content.replace(/\n/g, "\r\n") + "\r\n");
});
