// The Compaction section, drawn by the panel and filled in here.
//
// The markup arrives with ids and nothing in them; this asks the plugin what is
// set, fills the two controls, and saves when they change. Kept in its own file
// because a section that draws itself is how the panel expects to work, and
// because markup alone is inert.

(async function () {
  const select = document.getElementById('compactModel');
  const threshold = document.getElementById('compactThreshold');
  const keep = document.getElementById('compactKeep');
  const list = document.getElementById('compactList');
  if (!select || !threshold || !keep || !list) return;

  let state = {};
  try {
    state = await (await fetch('/api/compact')).json();
  } catch (_) {
    return;
  }

  // The models the provider actually offers, so the picker is never a guess.
  select.innerHTML = '';
  for (const name of state.models || []) {
    const option = document.createElement('option');
    option.value = name;
    option.textContent = name;
    if (name === state.model) option.selected = true;
    select.appendChild(option);
  }
  if (!state.model && select.options.length) {
    select.selectedIndex = 0;
  }

  threshold.value = state.threshold ?? '';
  keep.value = state.keep ?? '';

  // The summaries still standing, each with the one thing needed to undo it.
  const draw = (entries) => {
    list.innerHTML = '';
    if (!entries || !entries.length) {
      list.textContent = 'None yet.';
      return;
    }
    for (const e of entries) {
      const row = document.createElement('div');
      row.style.cssText = 'display:flex;gap:10px;align-items:baseline;padding:6px 0;border-bottom:1px solid var(--line,#2a2a2a)';
      const label = document.createElement('span');
      label.style.cssText = 'flex:1;cursor:pointer';
      label.title = 'Click to read the whole summary';
      label.textContent = e.made + ' · ~' + e.tokens + ' tokens · ' + e.peek;

      // Click the line to open the summary in full, click again to close. The
      // whole text is already here, so this costs nothing.
      let open = null;
      label.onclick = () => {
        if (open) {
          open.remove();
          open = null;
          return;
        }
        open = document.createElement('div');
        open.style.cssText = 'flex-basis:100%;white-space:pre-wrap;padding:8px 0 10px;opacity:.85;font-size:.92em';
        open.textContent = e.full || e.peek;
        row.appendChild(open);
      };
      const undo = document.createElement('button');
      undo.textContent = 'Undo';
      undo.type = 'button';
      undo.onclick = async () => {
        const res = await fetch('/api/compact/undo', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ index: e.index }),
        });
        if (!res.ok) {
          undo.textContent = 'Failed';
          undo.title = await res.text();
          return;
        }
        const fresh = await res.json();
        draw(fresh.list);
      };
      row.append(label, undo);
      list.appendChild(row);
    }
  };
  draw(state.list);

  // The panel is drawn once when the settings screen opens, but a compaction
  // happens from the chip above the composer — so re-read whenever the section
  // is looked at again, or the list shows whatever was true at load time.
  document.addEventListener('visibilitychange', async () => {
    if (document.visibilityState !== 'visible') return;
    try {
      const fresh = await (await fetch('/api/compact')).json();
      draw(fresh.list);
    } catch (_) {}
  });

  const save = async () => {
    const body = {
      model: select.value,
      threshold: Number(threshold.value) || 0,
      keep: Number(keep.value) || 0,
    };
    const res = await fetch('/api/compact', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    if (!res.ok) {
      // Say so where the person is looking rather than failing quietly.
      threshold.style.borderColor = 'var(--danger, #c0392b)';
      threshold.title = await res.text();
      return;
    }
    threshold.style.borderColor = '';
    threshold.title = '';
  };

  select.addEventListener('change', save);
  threshold.addEventListener('change', save);
  threshold.addEventListener('blur', save);
  keep.addEventListener('change', save);
  keep.addEventListener('blur', save);
})();
