// search over ports.json. terms are joined by "and" and "or", "not" or "!"
// negates one, and field:value asks one field
(() => {
	const $ = id => document.getElementById(id);
	const results = $("results");
	if (!results) return;

	const form = $("searchForm") || document.querySelector("main .search-box");
	const input = form.querySelector('input[type="text"]');
	const category = form.querySelector("select");
	const index = new URL(results.dataset.index, location);
	const limit = 200;
	let ports = [];

	const has = (text, v) => (text || "").toLowerCase().includes(v);
	const any = (list, v) => (list || []).some(text => has(text, v));
	const since = days => p => p.dt > Date.now() / 1000 - days * 86400;
	const never = () => false;

	const states = {
		broken: p => p.br || p.st === "failed",
		unmaintained: p => p.un,
		built: p => p.st === "success",
		unbuilt: p => !p.st,
		new: since(30),
		updated: since(7),
	};
	const fields = {
		name: v => p => has(p.n, v),
		description: v => p => has(p.d, v),
		category: v => p => p.c === v,
		license: v => p => has(p.l, v),
		maintainer: v => p => has(p.a, v),
		provides: v => p => any(p.pds, v),
		depends: v => p => any(p.dps, v),
		is: v => states[v] || never,
		since: v => {
			const [, n, unit] = /^(\d+)([dwm]?)$/.exec(v) || [];
			return n ? since(n * ({ w: 7, m: 30 }[unit] || 1)) : never;
		},
	};
	Object.assign(fields, { desc: fields.description, cat: fields.category, dep: fields.depends, author: fields.maintainer });

	// where a term without a field looks: as ticked, or name and description
	const places = [
		["search_name", true, fields.name],
		["search_desc", true, fields.description],
		["search_files", false, fields.provides],
		["search_deps", false, fields.depends],
	];
	const plain = v => {
		if (v === "*") return () => true;
		const tests = places.filter(([id, on]) => $(id) ? $(id).checked : on).map(([, , field]) => field(v));
		return p => tests.some(test => test(p));
	};

	const unquote = text => text.replace(/^"|"$/g, "");
	const term = text => {
		let negate = false;
		text = text.replace(/^(!\s*|not\s+)/, () => (negate = true, ""));
		const [, field, value] = /^(?:([a-z]+):)?(.*)$/.exec(text);
		const test = fields[field] ? fields[field](unquote(value)) : plain(unquote(text));
		return negate ? p => !test(p) : test;
	};

	const compile = query => {
		const groups = query.split(/\s*\|\|\s*|\s+or\s+/).filter(Boolean)
			.map(group => group.split(/\s*&&\s*|\s+and\s+/).filter(Boolean).map(term));
		return p => groups.some(tests => tests.every(test => test(p)));
	};

	const element = (tag, name, text) => {
		const e = document.createElement(tag);
		e.className = name;
		e.textContent = text;
		return e;
	};

	// the words of a plain query, marked where a description has them
	const marked = (text, query) => {
		const words = /:|^\*$/.test(query) ? [] :
			query.split(/\s+/).filter(w => w.length > 2 && !["and", "not"].includes(w.toLowerCase()));
		if (!words.length) return [text];
		const escaped = words.map(w => w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
		return text.split(new RegExp(`(${escaped.join("|")})`, "gi"))
			.map((part, i) => i % 2 ? element("span", "match-highlight", part) : part);
	};

	const link = (a, text, path) => {
		a.textContent = text;
		a.href = new URL(path, index);
	};

	const row = (p, query) => {
		const tr = $("result").content.firstElementChild.cloneNode(true);
		const [name, version, group, summary] = tr.cells;
		const status = p.st === "success" ? "success" : p.st === "failed" || p.br ? "failed" : "none";
		name.querySelector(".status-dot").classList.add(status);
		link(name.querySelector("a"), p.n, `ports/${p.c}/${p.n}/index.html`);
		version.textContent = p.v;
		link(group.querySelector("a"), "/" + p.c, `categories/${p.c}/index.html`);
		summary.append(...marked(p.d, query));
		if (p.un) summary.append(" ", element("span", "status-unmaintained", "unmaintained"));
		return tr;
	};

	const search = () => {
		const start = performance.now();
		const query = input.value.trim() || (category.value ? "*" : "");
		results.hidden = !query;
		if (!query) return;

		const match = compile(query.toLowerCase());
		const found = ports.filter(p => match(p) && (!category.value || p.c === category.value));
		const rows = found.slice(0, limit).map(p => row(p, query));
		if (found.length > limit) {
			const tr = document.createElement("tr");
			const td = element("td", "search-results-info", `showing first ${limit} of ${found.length} results, refine your search for more`);
			td.colSpan = 4;
			tr.append(td);
			rows.push(tr);
		}
		$("resultsBody").replaceChildren(...rows);
		$("resultCount").textContent = found.length;
		$("queryDisplay").textContent = query;
		$("searchTime").textContent = Math.round(performance.now() - start);
	};

	const address = () => {
		const url = new URL(location);
		url.searchParams.set("q", input.value);
		history.replaceState(null, "", url);
	};

	fetch(index)
		.then(response => {
			if (!response.ok) throw new Error(`${response.status} ${response.statusText}`);
			return response.json();
		})
		.then(data => {
			ports = data;
			const given = new URLSearchParams(location.search);
			// a form may ask for a state apart from the words, it becomes a term
			const is = given.get("is");
			input.value = [given.get("query") || given.get("q"), is && `is:${is}`].filter(Boolean).join(" and ");
			category.value = given.get("cat") || "";
			search();

			input.addEventListener("input", () => {
				const length = input.value.trim().length;
				if (length > 2 || length === 0 || input.value.trim() === "*") search();
			});
			category.addEventListener("change", search);
			form.addEventListener("submit", e => {
				e.preventDefault();
				address();
				search();
			});
			form.addEventListener("reset", () => results.hidden = true);
		})
		.catch(error => {
			results.hidden = false;
			results.textContent = `the port index did not load: ${error.message}`;
		});
})();
