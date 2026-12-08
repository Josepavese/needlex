package rendering

// visualElementsScript builds the actionable inventory in the page. The
// capture path executes it read-only: it attaches no listener and never
// clicks, types or focuses.
// visualElementsScript enumerates actionable controls with their page
// geometry. It reads only: no listener is attached and nothing is clicked.
const visualElementsScript = `(() => {
  const COLLECT = %d;
  const WINDOWED = %t;
  const WIN = { x: %f, y: %f, width: %f, height: %f };
  const SEL = 'a[href],area[href],button,input,select,textarea,summary,[role="button"],[role="link"],[role="tab"],[role="menuitem"],[role="checkbox"],[role="radio"],[role="switch"],[role="option"],[contenteditable=""],[contenteditable="true"],[onclick]';
  const text = (value) => String(value || '').replace(/\s+/g, ' ').trim();
  const nameOf = (el) => {
    const aria = text(el.getAttribute('aria-label'));
    if (aria) return aria;
    const by = text(el.getAttribute('aria-labelledby'));
    if (by) {
      const parts = by.split(' ').map((id) => {
        const target = document.getElementById(id);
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
    const placeholder = text(el.getAttribute('placeholder'));
    if (placeholder) return placeholder;
    if (el.tagName === 'INPUT' || el.tagName === 'SELECT' || el.tagName === 'TEXTAREA') return '';
    return text(el.innerText || el.textContent);
  };
  const pathOf = (el) => {
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && node !== document.documentElement) {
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
    return parts.join('>');
  };
  const kindOf = (el) => {
    const tag = el.tagName;
    const role = (el.getAttribute('role') || '').toLowerCase();
    const type = (el.getAttribute('type') || '').toLowerCase();
    if (tag === 'A' || tag === 'AREA') {
      return (el.getAttribute('href') || '').toLowerCase().startsWith('javascript:') ? 'js' : 'link';
    }
    if (tag === 'BUTTON' || tag === 'SUMMARY') return 'button';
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
    const style = getComputedStyle(el);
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
  const nodes = document.querySelectorAll(SEL);
  const elements = [];
  let total = 0;
  let truncated = false;
  for (let index = 0; index < nodes.length; index++) {
    if (index >= 6000) { truncated = true; break; }
    const el = nodes[index];
    if (!visible(el)) continue;
    total += 1;
    const rect = el.getBoundingClientRect();
    if (!overlaps(rect.x + scrollX, rect.y + scrollY, rect.width, rect.height)) continue;
    if (elements.length >= COLLECT) { truncated = true; continue; }
    elements.push({
      key: pathOf(el),
      kind: kindOf(el),
      tag: el.tagName.toLowerCase(),
      type: (el.getAttribute('type') || '').toLowerCase(),
      role: (el.getAttribute('role') || '').toLowerCase(),
      name: nameOf(el).slice(0, 160),
      href: (el.getAttribute('href') || '').slice(0, 300),
      scripted: el.hasAttribute('onclick') || (el.getAttribute('href') || '').toLowerCase().startsWith('javascript:'),
      disabled: el.disabled === true || (el.getAttribute('aria-disabled') || '').toLowerCase() === 'true',
      x: rect.x + scrollX,
      y: rect.y + scrollY,
      width: rect.width,
      height: rect.height
    });
  }
  return { elements: elements, total: total, truncated: truncated, scroll_x: scrollX, scroll_y: scrollY, viewport_width: window.innerWidth, viewport_height: window.innerHeight };
})()`
