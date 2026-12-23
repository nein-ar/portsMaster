// narrows the commits of the page by author, category and age
(() => {
	const list = document.getElementById("commit-list");
	if (!list) return;
	const commits = [...list.querySelectorAll(".commit-entry")];
	const [author, category, age] = ["author-filter", "category-filter", "timeframe-filter"]
		.map(id => document.getElementById(id));
	const none = list.querySelector("p");

	for (const name of [...new Set(commits.map(c => c.dataset.author))].sort())
		author.add(new Option(name, name));

	const touches = (commit, dir) =>
		[...commit.querySelectorAll(".commit-files span")].some(f => f.textContent.startsWith(dir + "/"));

	const apply = () => {
		const since = age.value ? Date.now() / 1000 - age.value * 86400 : 0;
		for (const c of commits)
			c.hidden = (author.value && c.dataset.author !== author.value) ||
				(category.value && !touches(c, category.value)) ||
				c.dataset.time < since;
		none.hidden = commits.some(c => !c.hidden);
	};
	for (const select of [author, category, age])
		select.addEventListener("change", apply);
})();
