package rendering

import "fmt"

// layoutSampleExpression builds the bounded collector. Visible means a
// non-empty box with a visible computed style; occluded is a hit-test at the
// box center, omitted when the center is outside the viewport. Primary is the
// first visible h1, else the first visible heading; a duplicated responsive
// section that is display:none contributes nothing, so the list is what the
// frame shows rather than what the source contains.
func layoutSampleExpression(samples, headingSamples int) string {
	return fmt.Sprintf(`(() => {
	const headingLimit = %d;
	const textLimit = %d;
	const sampleLimit = %d;
	const urlLimit = %d;
	const box = r => r.width > 0 && r.height > 0;
	const visible = el => {
		const r = el.getBoundingClientRect();
		if (!box(r)) return null;
		const cs = getComputedStyle(el);
		if (cs.display === 'none' || cs.visibility === 'hidden' || cs.visibility === 'collapse') return null;
		if (parseFloat(cs.opacity || '1') <= 0) return null;
		return r;
	};
	const rectOf = r => ({x: r.left + window.scrollX, y: r.top + window.scrollY, width: r.width, height: r.height});
	const occludedOf = (el, r) => {
		const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
		if (cx < 0 || cy < 0 || cx > window.innerWidth || cy > window.innerHeight) return undefined;
		const hit = document.elementFromPoint(cx, cy);
		return !(hit && (hit === el || el.contains(hit)));
	};
	const clipBoundsOf = (el, r) => {
		try {
			let left = 0, top = 0, right = window.innerWidth, bottom = window.innerHeight;
			for (let p = el.parentElement; p && p !== document.documentElement; p = p.parentElement) {
				const cs = getComputedStyle(p);
				if (!cs) return {clipping: 'unknown'};
				const clipsX = /(auto|scroll|hidden|clip)/.test(cs.overflowX);
				const clipsY = /(auto|scroll|hidden|clip)/.test(cs.overflowY);
				if (!clipsX && !clipsY) continue;
				const pr = p.getBoundingClientRect();
				if (!pr || !isFinite(pr.left) || !isFinite(pr.top) || !isFinite(pr.right) || !isFinite(pr.bottom)) return {clipping: 'unknown'};
				if (clipsX) { left = Math.max(left, pr.left); right = Math.min(right, pr.right); }
				if (clipsY) { top = Math.max(top, pr.top); bottom = Math.min(bottom, pr.bottom); }
			}
			if (!isFinite(r.left) || !isFinite(r.top) || !isFinite(r.right) || !isFinite(r.bottom)) return {clipping: 'unknown'};
			const x1 = Math.max(r.left, left), y1 = Math.max(r.top, top);
			const x2 = Math.min(r.right, right), y2 = Math.min(r.bottom, bottom);
			const clipped = r.left < left || r.right > right || r.top < top || r.bottom > bottom;
			return {
				clipping: clipped ? 'clipped' : 'unclipped',
				visible_bounds: rectOf({left: x1, top: y1, width: Math.max(0, x2 - x1), height: Math.max(0, y2 - y1)})
			};
		} catch (_) {
			return {clipping: 'unknown'};
		}
	};
	const clipOf = (el, r) => {
		const bounds = clipBoundsOf(el, r);
		if (bounds.clipping === 'unknown' || !bounds.visible_bounds) return {visible: false, clipped: false};
		return {visible: bounds.visible_bounds.width > 0 && bounds.visible_bounds.height > 0, clipped: bounds.clipping === 'clipped'};
	};
	const textOf = el => {
		const full = (el.textContent || '').replace(/\s+/g, ' ').trim();
		return {text: full.slice(0, textLimit), cut: full.length > textLimit};
	};
	const fontOf = el => {
		const cs = getComputedStyle(el);
		return {family: cs.fontFamily, size: cs.fontSize, weight: cs.fontWeight, line_height: cs.lineHeight};
	};
	const headingOf = el => {
		const r = visible(el);
		if (!r) return null;
		const t = textOf(el);
		const level = parseInt((el.getAttribute('aria-level') || el.tagName.substring(1) || '0'), 10) || 0;
		return {text: t.text, level: level, rect: rectOf(r), font: fontOf(el), text_truncated: t.cut || undefined, occluded: occludedOf(el, r)};
	};
	const headings = Array.from(document.querySelectorAll('h1,h2,h3,h4,h5,h6,[role="heading"]'));
	const visibleHeadings = [];
	let total = 0, cut = false;
	for (const el of headings) {
		const h = headingOf(el);
		if (!h) continue;
		total++;
		if (visibleHeadings.length < headingLimit) visibleHeadings.push(h);
		else cut = true;
	}
	let primary = null;
	for (const el of headings) {
		if (el.tagName !== 'H1' && el.getAttribute('role') !== 'heading') continue;
		const h = headingOf(el);
		if (h) { primary = h; break; }
	}
	if (!primary && visibleHeadings.length > 0) primary = visibleHeadings[0];
	let header = null;
	for (const el of document.querySelectorAll('header, nav, [role="navigation"], [role="banner"]')) {
		const r = visible(el);
		if (!r) continue;
		header = {rect: rectOf(r), position: getComputedStyle(el).position, visible: true};
		break;
	}
	let media = null;
	const mediaItems = [];
	let mediaTotal = 0, mediaCut = false;
	const mediaEls = Array.from(document.querySelectorAll('video, audio'));
	const mediaOf = el => {
		const r = visible(el);
		if (!r) return null;
		const states = ['nothing', 'metadata', 'current', 'future', 'enough'];
		const playback = el.ended ? 'ended' : (el.paused ? 'paused' : 'playing');
		const cs = getComputedStyle(el);
		const clip = clipBoundsOf(el, r);
		const isVideo = el.tagName === 'VIDEO';
		const item = {
			state: 'visible', tag: el.tagName.toLowerCase(), rect: rectOf(r),
			ready_state: states[el.readyState] || String(el.readyState),
			playback: playback, muted: el.muted, occluded: occludedOf(el, r),
			clipping: clip.clipping,
			visible_bounds: clip.visible_bounds
		};
		if (isVideo) {
			item.object_fit = cs.objectFit || undefined;
			item.object_position = cs.objectPosition || undefined;
			if (el.videoWidth > 0 && el.videoHeight > 0) {
				item.intrinsic = {width: el.videoWidth, height: el.videoHeight};
			}
		}
		return item;
	};
	for (const el of mediaEls) {
		const item = mediaOf(el);
		if (!item) continue;
		mediaTotal++;
		if (!media) media = item;
		if (mediaItems.length < sampleLimit) mediaItems.push(item);
		else mediaCut = true;
	}
	if (!media) media = {state: mediaEls.length > 0 ? 'hidden' : 'absent'};
	const labelOf = el => {
		const aria = (el.getAttribute('aria-label') || '').trim();
		if (aria) return aria.slice(0, textLimit);
		const labelledby = (el.getAttribute('aria-labelledby') || '').trim();
		if (labelledby) {
			const joined = labelledby.split(/\s+/).map(id => {
				const node = document.getElementById(id);
				return node ? (node.textContent || '') : '';
			}).join(' ').replace(/\s+/g, ' ').trim();
			if (joined) return joined.slice(0, textLimit);
		}
		const h = el.querySelector('h1,h2,h3,h4,h5,h6,[role="heading"]');
		if (h) {
			const t = textOf(h);
			if (t.text) return t.text;
		}
		return '';
	};
	const sectionEls = Array.from(document.querySelectorAll('section, [role="region"]'));
	const allSections = [];
	for (const el of sectionEls) {
		const r = visible(el);
		if (r) allSections.push({el: el, r: r});
	}
	const sectionSet = new Set(allSections.map(entry => entry.el));
	const sectionInfo = new Map();
	const visibleSections = [];
	let sectionTotal = 0, sectionsCut = false;
	for (const entry of allSections) {
		let nested = false;
		for (let p = entry.el.parentElement; p; p = p.parentElement) {
			if (sectionSet.has(p)) { nested = true; break; }
		}
		if (nested) continue;
		sectionTotal++;
		const info = {ordinal: sectionTotal, label: labelOf(entry.el)};
		sectionInfo.set(entry.el, info);
		if (visibleSections.length < sampleLimit) {
			visibleSections.push({
				ordinal: info.ordinal,
				label: info.label || undefined,
				rect: rectOf(entry.r)
			});
		} else {
			sectionsCut = true;
		}
	}
	const sectionFor = el => {
		for (let p = el.parentElement; p; p = p.parentElement) {
			const info = sectionInfo.get(p);
			if (info) return info;
		}
		return null;
	};
	const loadedOf = el => {
		if (el.tagName === 'IMG') {
			if (el.complete) {
				return el.naturalWidth > 0 ? {loaded: true, state: 'loaded'} : {loaded: false, state: 'failed'};
			}
			return {loaded: false, state: 'unobserved'};
		}
		if (el.error) return {loaded: false, state: 'failed'};
		return (el.readyState || 0) >= 1 ? {loaded: true, state: 'loaded'} : {loaded: false, state: 'unobserved'};
	};
	const groups = new Map();
	const assets = [];
	const seenURLs = new Set();
	let placementsTotal = 0, assetsCut = false;
	for (const el of document.querySelectorAll('img, video, audio')) {
		const r = visible(el);
		if (!r) continue;
		let raw = (el.currentSrc || el.getAttribute('src') || '').trim();
		if (!raw) continue;
		try { raw = new URL(raw, document.baseURI).href; } catch (_) {}
		seenURLs.add(raw);
		placementsTotal++;
		let group = groups.get(raw);
		if (!group) {
			if (groups.size >= sampleLimit) {
				assetsCut = true;
				continue;
			}
			const tag = el.tagName.toLowerCase();
			const urlCut = raw.length > urlLimit;
			group = {
				url: raw.slice(0, urlLimit),
				kind: tag === 'img' ? 'image' : tag,
				url_truncated: urlCut || undefined,
				placements: []
			};
			groups.set(raw, group);
			assets.push(group);
		}
		if (group.placements.length >= sampleLimit) {
			assetsCut = true;
			continue;
		}
		const sec = sectionFor(el);
		const clip = clipOf(el, r);
		const loaded = loadedOf(el);
		group.placements.push({
			rect: rectOf(r),
			section: sec && sec.label ? sec.label : undefined,
			section_ordinal: sec ? sec.ordinal : undefined,
			loaded: loaded.loaded,
			state: loaded.state,
			visible: clip.visible,
			clipped: clip.clipped || undefined
		});
	}
	if (seenURLs.size > assets.length) assetsCut = true;
	const storedPlacements = assets.reduce((sum, asset) => sum + asset.placements.length, 0);
	if (placementsTotal > storedPlacements) assetsCut = true;
	const missing = [];
	if (!primary) missing.push('primary_heading');
	if (total === 0) missing.push('headings');
	if (!header) missing.push('header_nav');
	if (media.state === 'absent') missing.push('media');
	if (sectionTotal === 0) missing.push('sections');
	if (seenURLs.size === 0) missing.push('assets');
	return JSON.stringify({
		primary_heading: primary, headings: visibleHeadings, headings_total: total,
		headings_truncated: cut || undefined, header_nav: header, media: media,
		media_items: mediaItems.length ? mediaItems : undefined,
		media_total: mediaTotal, media_truncated: mediaCut || undefined,
		sections: visibleSections, sections_total: sectionTotal,
		sections_truncated: sectionsCut || undefined,
		assets: assets, assets_total: seenURLs.size,
		asset_placements_total: placementsTotal, assets_truncated: assetsCut || undefined,
		missing: missing.length ? missing : undefined,
		truncated: cut || undefined
	});
})()`, headingSamples, layoutTextLimit, samples, layoutURLLimit)
}
