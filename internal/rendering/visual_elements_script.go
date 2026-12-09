package rendering

// visualElementsScript enumerates actionable controls with their page
// geometry. It reads only: no listener is attached and nothing is clicked.
// It walks open shadow roots and same-origin iframes, so a component-based page
// exposes the same map as a plain document; cross-origin frames are skipped
// because the page cannot be read from here.
const visualElementsScript = `(() => {
  const COLLECT = %d;
  const WINDOWED = %t;
  const WIN = { x: %f, y: %f, width: %f, height: %f };
  const SEL = 'a[href],area[href],button,input,select,textarea,summary,[role="button"],[role="link"],[role="tab"],[role="menuitem"],[role="checkbox"],[role="radio"],[role="switch"],[role="option"],[contenteditable=""],[contenteditable="true"],[onclick]';
  const text = (value) => String(value || '').replace(/\s+/g, ' ').trim();
  const docOf = (el) => el.ownerDocument || document;
  const viewOf = (el) => docOf(el).defaultView || window;
  const pathOf = (el) => {
    const parts = [];
    let node = el;
    const rootDoc = docOf(el);
    while (node && node.nodeType === 1 && node !== rootDoc.documentElement) {
      let part = node.tagName.toLowerCase();
      if (node.id) { parts.unshift(part + '#' + node.id); break; }
      const parent = node.parentElement;
      if (parent) {
        const siblings = Array.prototype.filter.call(parent.children, (child) => child.tagName === node.tagName);
        if (siblings.length > 1) part += ':nth-of-type(' + (siblings.indexOf(node) + 1) + ')';
      }
      parts.unshift(part);
      node = node.parentElement;
    }
    const path = parts.join('>');
    const root = el.getRootNode ? el.getRootNode() : null;
    if (root && root.nodeType === 11 && root.host) return pathOf(root.host) + '>>>' + path;
    return path;
  };
  const labelOf = (el) => {
    if (el.labels && el.labels.length) {
      const labels = Array.prototype.map.call(el.labels, (item) => text(item.innerText || item.textContent)).filter(Boolean);
      if (labels.length) return text(labels.join(' '));
    }
    return '';
  };
  const placeholderOf = (el) => text(el.getAttribute('placeholder'));
  const filledOf = (el) => {
    if (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA') return String(el.value || '').length > 0;
    if (el.tagName === 'SELECT') return String(el.value || '').length > 0;
    if (el.isContentEditable) return text(el.textContent).length > 0;
    return false;
  };
  const requiredOf = (el) => el.required === true || (el.getAttribute('aria-required') || '').toLowerCase() === 'true';
  const nameOf = (el) => {
    const aria = text(el.getAttribute('aria-label'));
    if (aria) return aria;
    const by = text(el.getAttribute('aria-labelledby'));
    if (by) {
      const parts = by.split(' ').map((id) => {
        const target = docOf(el).getElementById(id);
        return target ? text(target.innerText || target.textContent) : '';
      }).filter(Boolean);
      if (parts.length) return text(parts.join(' '));
    }
    const type = (el.getAttribute('type') || 'text').toLowerCase();
    if (el.tagName === 'INPUT') {
      if (type === 'submit' || type === 'button' || type === 'reset') return text(el.value) || type;
      if (type === 'image') return text(el.alt) || 'image';
    }
    const alt = text(el.getAttribute('alt'));
    if (alt) return alt;
    const title = text(el.getAttribute('title'));
    if (title) return title;
    const label = labelOf(el);
    if (label) return label;
    const placeholder = placeholderOf(el);
    if (placeholder) return placeholder;
    if (el.tagName === 'INPUT' || el.tagName === 'SELECT' || el.tagName === 'TEXTAREA') return '';
    return text(el.innerText || el.textContent);
  };
  const kindOf = (el) => {
    const tag = el.tagName;
    const role = (el.getAttribute('role') || '').toLowerCase();
    const type = (el.getAttribute('type') || '').toLowerCase();
    if (tag === 'A' || tag === 'AREA') {
      return (el.getAttribute('href') || '').toLowerCase().startsWith('javascript:') ? 'js' : 'link';
    }
    if (tag === 'BUTTON' || tag === 'SUMMARY') return 'button';
    if (el.isContentEditable) return 'input';
    if (tag === 'INPUT') {
      return (type === 'submit' || type === 'button' || type === 'reset' || type === 'image') ? 'button' : 'input';
    }
    if (tag === 'SELECT' || tag === 'TEXTAREA') return 'input';
    if (role === 'link') return 'link';
    if (role === 'button' || role === 'tab' || role === 'menuitem' || role === 'switch' || role === 'option') return 'button';
    if (role === 'checkbox' || role === 'radio' || role === 'textbox' || role === 'combobox' || role === 'searchbox') return 'input';
    return 'js';
  };
  const visible = (el) => {
    const style = viewOf(el).getComputedStyle(el);
    if (style.display === 'none' || style.visibility === 'hidden' || style.opacity === '0') return false;
    const rect = el.getBoundingClientRect();
    return rect.width >= 4 && rect.height >= 4;
  };
  const scrollX = window.scrollX || window.pageXOffset || 0;
  const scrollY = window.scrollY || window.pageYOffset || 0;
  const windowRect = WINDOWED ? WIN : { x: scrollX, y: scrollY, width: window.innerWidth, height: window.innerHeight };
  const overlaps = (x, y, width, height) =>
    x < windowRect.x + windowRect.width && x + width > windowRect.x &&
    y < windowRect.y + windowRect.height && y + height > windowRect.y;
  const candidates = [];
  const scan = (root, prefix, offsetX, offsetY, frameScrollX, frameScrollY) => {
    const all = root.querySelectorAll('*');
    for (let index = 0; index < all.length; index++) {
      if (scanned >= 12000) return;
      const el = all[index];
      scanned += 1;
      if (el.matches(SEL)) candidates.push({ el: el, prefix: prefix, offsetX: offsetX, offsetY: offsetY, scrollX: frameScrollX, scrollY: frameScrollY });
      if (el.shadowRoot) scan(el.shadowRoot, prefix, offsetX, offsetY, frameScrollX, frameScrollY);
      if (el.tagName === 'IFRAME') {
        let frameDoc = null;
        try { frameDoc = el.contentDocument; } catch (error) { frameDoc = null; }
        if (!frameDoc || !frameDoc.documentElement) continue;
        const rect = el.getBoundingClientRect();
        const frameView = frameDoc.defaultView || window;
        const innerScrollX = frameView.scrollX || 0;
        const innerScrollY = frameView.scrollY || 0;
        const frameX = offsetX + rect.left + frameScrollX + (el.clientLeft || 0);
        const frameY = offsetY + rect.top + frameScrollY + (el.clientTop || 0);
        scan(frameDoc, prefix + pathOf(el) + '>>>', frameX, frameY, innerScrollX, innerScrollY);
      }
    }
  };
  let scanned = 0;
  scan(document, '', 0, 0, scrollX, scrollY);
  const elements = [];
  let total = 0;
  let truncated = false;
  for (let index = 0; index < candidates.length; index++) {
    if (index >= 6000) { truncated = true; break; }
    const candidate = candidates[index];
    const el = candidate.el;
    if (!visible(el)) continue;
    total += 1;
    const rect = el.getBoundingClientRect();
    const pageX = candidate.offsetX + rect.x + candidate.scrollX;
    const pageY = candidate.offsetY + rect.y + candidate.scrollY;
    if (!overlaps(pageX, pageY, rect.width, rect.height)) continue;
    if (elements.length >= COLLECT) { truncated = true; continue; }
    const type = (el.getAttribute('type') || '').toLowerCase();
    const effectiveType = type || (el.tagName === 'INPUT' ? 'text' : el.tagName === 'TEXTAREA' ? 'textarea' : el.tagName === 'SELECT' ? 'select' : el.isContentEditable ? 'text' : '');
    elements.push({
      key: candidate.prefix + pathOf(el),
      kind: kindOf(el),
      tag: el.tagName.toLowerCase(),
      type: effectiveType,
      role: (el.getAttribute('role') || '').toLowerCase(),
      name: nameOf(el).slice(0, 160),
      label: labelOf(el).slice(0, 160),
      placeholder: placeholderOf(el).slice(0, 120),
      required: requiredOf(el),
      filled: filledOf(el),
      href: (el.getAttribute('href') || '').slice(0, 300),
      scripted: el.hasAttribute('onclick') || (el.getAttribute('href') || '').toLowerCase().startsWith('javascript:'),
      disabled: el.disabled === true || (el.getAttribute('aria-disabled') || '').toLowerCase() === 'true',
      x: pageX,
      y: pageY,
      width: rect.width,
      height: rect.height
    });
  }
  return { elements: elements, total: total, truncated: truncated, scroll_x: scrollX, scroll_y: scrollY, viewport_width: window.innerWidth, viewport_height: window.innerHeight };
})()`
