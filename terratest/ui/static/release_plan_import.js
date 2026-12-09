//#region terratest/ui/vue/src/release-plan-text.mjs
function e(e) {
	let t = e;
	if (/MIME-Version:/i.test(e.slice(0, 2e3))) {
		let n = e.match(/boundary\s*=\s*"?([^"\r\n;]+)/i)?.[1];
		if (!n) throw Error("This Word export has no readable MIME boundary. Try exporting it again.");
		let r = e.split(`--${n}`).find((e) => /^\s*Content-Type:\s*text\/html/im.test(e));
		if (!r) throw Error("This Word export contains no HTML planner.");
		let i = r.search(/\r?\n\r?\n/), a = r.slice(0, i);
		if (t = r.slice(i).replace(/^\s*\r?\n/, "").trim(), /Content-Transfer-Encoding:\s*quoted-printable/i.test(a)) {
			let e = [], n = t.replace(/=\r?\n/g, "");
			for (let t = 0; t < n.length; t++) n[t] === "=" && /^[0-9a-f]{2}$/i.test(n.slice(t + 1, t + 3)) ? (e.push(parseInt(n.slice(t + 1, t + 3), 16)), t += 2) : e.push(n.charCodeAt(t));
			t = new TextDecoder(a.match(/charset\s*=\s*"?([^"\s;]+)/i)?.[1] || "utf-8").decode(new Uint8Array(e));
		} else /Content-Transfer-Encoding:\s*base64/i.test(a) && (t = new TextDecoder().decode(Uint8Array.from(atob(t.replace(/\s/g, "")), (e) => e.charCodeAt(0))));
	}
	if (!/<(?:html|body|table)\b/i.test(t)) throw Error("This is a binary .doc file. Download the Tentative Release Planning document from Confluence as a Word export and upload it here.");
	return t.replace(/<(script|style)\b[^>]*>[\s\S]*?<\/\1>/gi, "").replace(/<!--[\s\S]*?-->/g, "").replace(/<h[1-6]\b[^>]*>/gi, "\n## ").replace(/<\/(?:h[1-6]|p|div|tr|td|th|li|ul|ol)>|<br\b[^>]*>/gi, "\n").replace(/<[^>]*>/g, "").replace(/&(#x[0-9a-f]+|#\d+|nbsp|amp|lt|gt|quot|apos);/gi, (e, t) => {
		if (t[0] === "#") {
			let e = t[1].toLowerCase() === "x" ? parseInt(t.slice(2), 16) : Number(t.slice(1));
			return e > 0 && e <= 1114111 ? String.fromCodePoint(e) : "";
		}
		return {
			nbsp: " ",
			amp: "&",
			lt: "<",
			gt: ">",
			quot: "\"",
			apos: "'"
		}[t.toLowerCase()];
	}).split(/\r?\n/).map((e) => e.trim()).filter(Boolean).join("\n");
}
//#endregion
//#region terratest/ui/vue/src/release-plan-import.mjs
async function t(t) {
	let n = t.name.split(".").pop().toLowerCase();
	if (n === "pdf" || t.type.split(";")[0] === "application/pdf" || /^\s*%PDF-/.test(await t.slice(0, 1024).text())) throw Error("PDF files are unsupported. Download the Tentative Release Planning document from Confluence as a Word export and upload it here.");
	switch (n) {
		case "txt":
		case "md": return t.text();
		case "doc":
		case "html":
		case "htm":
		case "mht":
		case "mhtml": return e(await t.text());
		case "docx": {
			let { readDOCX: e } = await import("./plan-import/release-plan-docx.js");
			return e(t);
		}
		default: throw Error("Download the Tentative Release Planning document from Confluence as a Word export and upload it here.");
	}
}
//#endregion
export { t as readPlanFile };
