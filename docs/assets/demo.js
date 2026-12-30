// Exercice local. Le texte de la note et l’historique viennent des mêmes écritures.
(() => {
  const story = $('#story');
  const first = '# Ports locaux d’Atlas\nInterface : 3000';
  const extra = '\nAPI : 9000';
  const draft = first.replace('3000', '5173');
  const stale = {op: 'codex-01', base: 'v1', text: draft};
  const intro = [
    {
      label: 'Création', title: 'Claude Code crée la note',
      text: 'Claude Code indique le port 3000 pour l’interface. La note est nouvelle, donc il envoie le texte sans base. Mnémosyne enregistre v1.',
      actor: 'claude', claude: 'Crée v1', codex: 'En attente',
      tool: 'replace', args: {op: 'claude-01', text: first}
    },
    {
      label: 'Lecture', title: 'Vous lisez la première version',
      text: 'Vous gardez le texte et son identifiant v1. Vous remplacez 3000 par 5173 dans votre brouillon. Pour le moment, la note partagée reste inchangée.',
      actor: 'codex', claude: 'A écrit v1', codex: 'Lit v1',
      tool: 'read'
    },
    {
      label: 'Ajout', title: 'Claude Code ajoute le port de l’API',
      text: 'Pendant que vous préparez votre correction, Claude Code ajoute une ligne pour l’API. La note passe en v2. Votre brouillon repose encore sur v1.',
      actor: 'claude', claude: 'Ajout en v2', codex: 'Base v1',
      tool: 'append', args: {op: 'claude-02', text: extra}
    },
    {
      label: 'Conflit', title: 'Votre correction est refusée. Que faites-vous ?',
      text: 'Vous proposez le port 5173 à partir de v1. Mnémosyne attend v2, qui contient aussi le port de l’API. Cette tentative ne crée aucune révision.',
      actor: 'codex', claude: 'A écrit v2', codex: 'v1 refusée',
      tool: 'replace', args: stale,
      choices: [
        ['read', 'book', 'Relire la note', 'Ouvrir la version v2'],
        ['retry', 'sync', 'Réessayer tel quel', 'Renvoyer le brouillon sur v1'],
        ['stop', 'close', 'Abandonner', 'Ne rien publier']
      ]
    }
  ];
  const review = {
    label: 'Relecture', title: 'Quel texte voulez-vous publier sur v2 ?',
    text: 'Vous avez maintenant la bonne base. Votre brouillon corrige l’interface, mais il manque la ligne de Claude Code. Le texte envoyé remplacera toute la note.',
    actor: 'codex', claude: 'A écrit v2', codex: 'Lit v2',
    tool: 'read',
    choices: [
      ['merge', 'layers', 'Réunir les deux modifications', 'Interface 5173 et API 9000'],
      ['overwrite', 'pen', 'Publier mon brouillon seul', 'Interface 5173 uniquement']
    ]
  };
  const outcomes = {
    retry: {
      title: 'Même conflit, toujours deux révisions',
      text: 'La base v1 est toujours dépassée. Mnémosyne refuse à nouveau l’écriture. L’interface reste sur 3000 et le port de l’API est conservé.',
      actor: 'codex', claude: 'A écrit v2', codex: 'Nouvel échec',
      tool: 'replace', args: stale
    },
    stop: {
      title: 'La note reste en v2',
      text: 'Vous gardez votre correction pour vous. Aucun appel supplémentaire ne part. Les deux révisions de Claude Code restent dans l’historique et l’interface indique encore 3000.',
      claude: 'A écrit v2', codex: 'Abandon'
    },
    merge: {
      title: 'Les deux contributions sont conservées',
      text: 'Votre correction sur v2 est acceptée. Vous avez créé v3 avec le port 5173 pour l’interface et le port 9000 pour l’API. Les deux versions précédentes restent consultables.',
      actor: 'codex', claude: 'API conservée', codex: 'Publie v3',
      tool: 'replace', args: {op: 'codex-02', base: 'v2', text: draft + extra}
    },
    overwrite: {
      title: 'La ligne de l’API a disparu de la note',
      text: 'Vous avez fourni la bonne base, donc Mnémosyne accepte votre texte. Votre brouillon ne contenait que l’interface. Ouvrez v2 dans l’historique pour retrouver le port de l’API.',
      actor: 'codex', claude: 'API retirée', codex: 'Publie v3',
      tool: 'replace', args: {op: 'codex-02', base: 'v2', text: draft}
    }
  };

  const conflictIndex = intro.length - 1;
  const auto = $('#auto');
  const back = $('#back');
  const forward = $('#forward');
  const jump = $('#jump');
  const duration = 6000;
  story.style.setProperty('--duration', duration + 'ms');
  let steps = intro;
  let index = 0;
  let timer;

  // Une lecture, un abandon ou un replace fondé sur une ancienne version
  // ne modifie ni la note ni son journal. Les identifiants sont abrégés.
  function replay() {
    const revisions = [];
    let conflict = false;
    for (const {actor, tool, args} of steps.slice(0, index + 1)) {
      const current = revisions.at(-1);
      conflict = tool === 'replace' && args.base !== current?.id;
      if (!tool || tool === 'read' || conflict) continue;
      const text = tool === 'append' ? current.text + args.text : args.text;
      revisions.push({
        id: 'v' + (revisions.length + 1), author: actor === 'claude' ? 'Claude Code' : 'Codex',
        tool, text, event: args.text
      });
    }
    return {revisions, conflict};
  }

  function showHistory(revisions) {
    const list = $('.versions', story);
    const preview = $('#revision-preview');
    preview.hidden = true;
    list.replaceChildren();
    $('.total', story).textContent = revisions.length + (revisions.length === 1 ? ' révision' : ' révisions');
    for (const revision of revisions) {
      const button = el('button');
      button.append(el('b', revision.id), el('span', revision.author));
      button.setAttribute('aria-expanded', 'false');
      button.setAttribute('aria-controls', preview.id);
      button.setAttribute('aria-label', 'Consulter ' + revision.id + ' de ' + revision.author);
      button.onclick = () => {
        playback(false);
        const close = button.getAttribute('aria-expanded') === 'true';
        for (const b of list.children) b.setAttribute('aria-expanded', false);
        preview.hidden = close;
        if (close) return;
        button.setAttribute('aria-expanded', true);
        const event = revision.tool === 'append'
          ? 'L’événement append contient uniquement l’ajout « ' + revision.event.trim() + ' ».'
          : 'L’événement replace contient le texte complet.';
        preview.replaceChildren(
          el('strong', 'Note après ' + revision.id + ' · ' + revision.author),
          el('code', revision.text),
          el('p', event)
        );
        preview.scrollIntoView({block: 'nearest'});
      };
      list.append(button);
    }
  }

  const progress = $('.story-steps', story);
  const stages = [...intro, review, {label: 'Résultat'}];
  const buttons = stages.map((_, i) => {
    const button = el('button');
    button.append(el('b', i + 1), el('span'));
    button.onclick = () => seek(i);
    progress.append(button);
    return button;
  });

  function show(i) {
    index = i;
    const step = steps[i];
    const {actor, tool, args, choices} = step;
    const {revisions, conflict} = replay();
    const current = revisions.at(-1);
    const corrected = current.text.includes('5173');
    const hasAPI = current.text.includes(extra);
    const finished = step.label === 'Résultat';
    story.dataset.stage = step.label;
    story.classList.toggle('refused', conflict);
    story.classList.toggle('corrected', corrected);
    story.classList.toggle('omitted', corrected && !hasAPI);
    buttons.forEach((b, n) => {
      const {label} = steps[n] || stages[n];
      b.setAttribute('aria-label', 'Étape ' + (n + 1) + ' · ' + label);
      $('span', b).textContent = label;
      if (i === n) b.setAttribute('aria-current', 'step');
      else b.removeAttribute('aria-current');
      b.disabled = !steps[n];
      b.hidden = finished && !steps[n];
    });
    for (const agent of ['claude', 'codex']) {
      const node = $('.actor.' + agent, story);
      node.classList.toggle('speaking', agent === actor);
      $('span', node).textContent = step[agent];
    }
    $('.store b', story).textContent = current.id;
    $('.interface b', story).textContent = corrected ? '5173' : '3000';
    $('.note del', story).hidden = !corrected;
    $('.backend', story).style.visibility = hasAPI ? 'visible' : 'hidden';
    for (const rail of all('.rail', story)) {
      rail.replaceChildren();
      rail.removeAttribute('data-way');
    }
    if (actor) {
      const rail = $('.from-' + actor, story);
      rail.dataset.way = conflict ? 'refused' : actor === 'claude' || tool === 'read' ? 'right' : 'left';
      const packet = el('span', '', 'packet');
      packet.append(icon('paper'));
      rail.append(packet);
      if (conflict) rail.append(icon('close'));
    }
    $('.counter', story).textContent = finished ? 'Bilan' : choices ? 'À vous' : 'Étape ' + (i + 1);
    $('.narration h2', story).textContent = step.title;
    $('.narration p', story).textContent = step.text;
    const decisions = $('.decisions', story);
    decisions.hidden = !choices;
    decisions.replaceChildren();
    for (const [action, symbol, label, caption] of choices || []) {
      const button = el('button');
      button.dataset.action = action;
      button.append(icon(symbol), el('strong', label), el('span', caption));
      button.onclick = () => choose(action);
      decisions.append(button);
    }
    showHistory(revisions);
    $('details', story).hidden = !tool;
    if (tool) {
      $('summary code', story).textContent = 'knowledge_' + tool;
      $('#arguments-demo').textContent = JSON.stringify({
        space: 'demo', page: 'projets/atlas', block: 'ports-locaux', ...args
      }, null, 2);
      $('details p', story).textContent = conflict
        ? 'Erreur d’outil MCP « stale revision ». L’équivalent en HTTP est le statut 409. Aucune révision créée.'
        : tool === 'read' ? 'Note lue · current.id = ' + current.id
          : 'Écriture acceptée · events[0].id = ' + current.id;
    }
    auto.hidden = !!choices;
    back.disabled = i === 0;
    forward.hidden = !!choices || finished;
    jump.hidden = !!choices;
    jump.textContent = finished ? 'Essayer un autre choix' : 'Aller au conflit';
    if (choices || finished) {
      $('.narration h2', story).focus({preventScroll: true});
      if ($('.revisions', story).getBoundingClientRect().bottom > window.innerHeight ||
          $('.scene', story).getBoundingClientRect().top < 0) {
        story.scrollIntoView({block: 'start'});
      }
    }
  }

  function choose(action) {
    if (action === 'read') steps = [...intro, review];
    else steps = [...steps, {label: 'Résultat', ...outcomes[action]}];
    seek(steps.length - 1);
  }
  function playback(playing) {
    clearInterval(timer);
    timer = null;
    if (playing && index < conflictIndex) {
      timer = setInterval(() => {
        show(index + 1);
        if (index === conflictIndex) playback(false);
      }, duration);
    }
    story.classList.toggle('playing', !!timer);
    const finished = steps[index].label === 'Résultat';
    $('use', auto).setAttribute('href', timer ? '#pause' : finished ? '#sync' : '#play');
    $('span', auto).textContent = timer ? 'Pause' : finished ? 'Rejouer' : 'Lecture auto';
  }
  function seek(i) {
    if (i < 0 || i >= steps.length) return;
    if (i <= conflictIndex) steps = intro;
    else steps = steps.slice(0, i + 1);
    show(i);
    playback(false);
  }
  back.onclick = () => seek(index - 1);
  forward.onclick = () => seek(index + 1);
  jump.onclick = () => seek(conflictIndex);
  auto.onclick = () => steps[index].label === 'Résultat' ? seek(0) : playback(!timer);
  story.onkeydown = e => {
    if (e.key !== 'ArrowLeft' && e.key !== 'ArrowRight' || e.altKey || e.ctrlKey || e.metaKey) return;
    e.preventDefault();
    seek(index + (e.key === 'ArrowRight' ? 1 : -1));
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
