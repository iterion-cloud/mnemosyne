// Simulation locale. Les six états sont indépendants pour permettre un saut direct.
(() => {
  const story = $('#story');
  const first = '# Ports locaux d’Atlas\nInterface : 3000';
  const extra = '\nAPI : 9000';
  const edit = first.replace('3000', '5173');
  const steps = [
    {
      label: 'Création', title: 'Claude Code crée la note',
      text: 'Claude Code indique le port 3000 pour l’interface. La note est nouvelle, donc il envoie le texte sans base. Mnémosyne enregistre v1.',
      actor: 'claude', version: 'v1', claude: 'Crée v1', codex: 'En attente',
      tool: 'replace', args: {op: 'claude-01', text: first}
    },
    {
      label: 'Lecture', title: 'Codex lit la première version',
      text: 'Codex garde le texte et son identifiant v1. Il constate que l’interface utilise désormais le port 5173 et prépare une correction.',
      actor: 'codex', version: 'v1', claude: 'A écrit v1', codex: 'Lit v1',
      tool: 'read'
    },
    {
      label: 'Ajout', title: 'Claude Code ajoute le port de l’API',
      text: 'Pendant que Codex prépare sa correction, Claude Code ajoute une ligne pour l’API. La note passe en v2. Codex travaille encore sur v1.',
      actor: 'claude', version: 'v2', claude: 'Ajout en v2', codex: 'Base v1',
      tool: 'append', args: {op: 'claude-02', text: extra}
    },
    {
      label: 'Conflit', title: 'Mnémosyne refuse la correction',
      text: 'Codex propose le port 5173 sur la base de v1. Son texte effacerait la ligne ajoutée par Claude Code. Mnémosyne signale le conflit et garde v2 intacte.',
      actor: 'codex', version: 'v2', claude: 'A écrit v2', codex: 'v1 refusée',
      tool: 'replace', args: {op: 'codex-01', base: 'v1', text: edit}, conflict: true
    },
    {
      label: 'Relecture', title: 'Codex relit la note avant de corriger',
      text: 'Codex récupère v2. Il reprend les deux lignes, garde le port 9000 de l’API et modifie uniquement le port de l’interface.',
      actor: 'codex', version: 'v2', claude: 'A écrit v2', codex: 'Lit v2',
      tool: 'read'
    },
    {
      label: 'Correction', title: 'Codex enregistre les deux contributions',
      text: 'Codex envoie le texte complet avec la base v2 et un nouvel identifiant d’opération. La version v3 contient les deux bons ports. Les trois versions restent dans l’historique.',
      actor: 'codex', version: 'v3', claude: 'API conservée', codex: 'Corrige en v3',
      tool: 'replace', args: {op: 'codex-02', base: 'v2', text: edit + extra}
    }
  ];
  const controls = $('.story-steps', story);
  const auto = $('#auto');
  const back = $('#back');
  const forward = $('#forward');
  const duration = 6000;
  story.style.setProperty('--duration', duration + 'ms');
  let index = 0;
  let timer;
  const last = steps.length - 1;
  const buttons = steps.map((step, i) => {
    const button = el('button');
    button.setAttribute('aria-label', 'Étape ' + (i + 1) + ' · ' + step.label);
    button.append(el('b', i + 1), el('span', step.label));
    button.onclick = () => seek(i);
    controls.append(button);
    return button;
  });

  function show(i) {
    index = i;
    const step = steps[i];
    const {actor, version, tool, conflict, args} = step;
    const note = $('.note', story);
    const corrected = version === 'v3';
    story.dataset.stage = step.label;
    buttons.forEach((b, n) => {
      if (i === n) b.setAttribute('aria-current', 'step');
      else b.removeAttribute('aria-current');
    });
    for (const agent of ['claude', 'codex']) {
      const node = $('.actor.' + agent, story);
      node.classList.toggle('speaking', agent === actor);
      $('span', node).textContent = step[agent];
    }
    // Seule la révision acceptée apparaît au centre, y compris pendant le refus.
    $('.store b', story).textContent = version;
    $('.interface b', note).textContent = corrected ? '5173' : '3000';
    $('del', note).hidden = !corrected;
    $('.backend', note).style.visibility = version === 'v1' ? 'hidden' : 'visible';
    for (const rail of all('.rail', story)) {
      rail.replaceChildren();
      rail.removeAttribute('data-way');
    }
    const rail = $('.from-' + actor, story);
    rail.dataset.way = conflict ? 'refused' : actor === 'claude' || tool === 'read' ? 'right' : 'left';
    const packet = el('span', '', 'packet');
    packet.append(icon('paper'));
    rail.append(packet);
    if (conflict) rail.append(icon('close'));
    $('.counter', story).textContent = (i + 1) + ' / ' + steps.length;
    $('.narration h2', story).textContent = step.title;
    $('.narration p', story).textContent = step.text;
    $('summary code', story).textContent = 'knowledge_' + tool;
    $('#arguments-demo').textContent = JSON.stringify({
      space: 'demo', page: 'projets/atlas', block: 'ports-locaux', ...args
    }, null, 2);
    $('details p', story).textContent = conflict
      ? 'Erreur d’outil MCP « stale revision ». L’équivalent en HTTP est le statut 409. Aucune révision créée.'
      : tool === 'read' ? 'Note lue · current.id = ' + version
        : 'Écriture acceptée · events[0].id = ' + version;
    back.disabled = i === 0;
    forward.disabled = i === last;
  }

  function playback(playing) {
    clearInterval(timer);
    timer = null;
    if (playing) {
      if (index === last) show(0);
      timer = setInterval(() => {
        show(index + 1);
        if (index === last) playback(false);
      }, duration);
    }
    story.classList.toggle('playing', playing);
    $('use', auto).setAttribute('href', playing ? '#pause' : index === last ? '#sync' : '#play');
    $('span', auto).textContent = playing ? 'Pause' : index === last ? 'Rejouer' : 'Lecture auto';
  }
  function seek(i) {
    show(i);
    playback(false);
  }
  back.onclick = () => seek(index - 1);
  forward.onclick = () => seek(index + 1);
  auto.onclick = () => playback(!timer);
  story.onkeydown = e => {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight' || e.altKey || e.ctrlKey || e.metaKey) return;
    e.preventDefault();
    seek(Math.max(0, Math.min(last, index + (e.key === 'ArrowRight' ? 1 : -1))));
    buttons[index].focus({preventScroll: true});
  };
  $('details', story).ontoggle = e => {
    if (e.target.open) playback(false);
  };
  window.addEventListener('hashchange', () => playback(false));
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) playback(false);
  });
  document.addEventListener('focusin', e => {
    if (timer && !story.contains(e.target)) playback(false);
  });
  seek(0);
})();
