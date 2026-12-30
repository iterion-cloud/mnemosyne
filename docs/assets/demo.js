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
      text: 'Vous proposez le port 5173 à partir de v1. Mnémosyne joint v2 au refus. Elle contient aussi le port de l’API. Cette tentative ne crée aucune révision.',
      actor: 'codex', claude: 'A écrit v2', codex: 'v1 refusée',
      tool: 'replace', args: stale,
      guide: {
        action: 'read', title: 'Mnémosyne détecte le conflit',
        text: 'Codex a préparé sa correction sur v1. Le service refuse le remplacement et renvoie la note complète en v2. Codex peut l’utiliser tout de suite.'
      },
      choices: [
        ['read', 'book', 'Relire la note', 'Voir la v2 jointe au refus'],
        ['retry', 'sync', 'Réessayer tel quel', 'Renvoyer le brouillon sur v1'],
        ['stop', 'close', 'Abandonner', 'Ne rien publier']
      ]
    }
  ];
  const review = {
    label: 'Relecture', title: 'Quel texte voulez-vous publier sur v2 ?',
    text: 'Vous lisez v2 dans la réponse, sans nouvel appel. Votre brouillon corrige l’interface, mais il manque la ligne de Claude Code. Le texte envoyé remplacera toute la note.',
    actor: 'codex', claude: 'A écrit v2', codex: 'Lit v2',
    response: true,
    guide: {
      action: 'merge', title: 'Codex retrouve la ligne de Claude Code',
      text: 'Codex lit v2 dans le refus, sans nouvel appel. Il change le port de l’interface en 5173, garde le port 9000 de l’API et prépare un nouvel envoi basé sur v2.'
    },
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
      text: 'Mnémosyne accepte le texte complet envoyé par Codex avec la base v2. La v3 contient le port 5173 pour l’interface et le port 9000 pour l’API.',
      actor: 'codex', claude: 'API conservée', codex: 'Publie v3',
      canVerify: true,
      tool: 'replace', args: {op: 'codex-02', base: 'v2', text: draft + extra}
    },
    overwrite: {
      title: 'La ligne de l’API a disparu de la note',
      text: 'Votre brouillon a remplacé tout le texte. Pour récupérer la ligne de Claude Code en gardant le port 5173, ouvrez v2 dans l’historique.',
      actor: 'codex', claude: 'API retirée', codex: 'Publie v3',
      recoverable: true,
      tool: 'replace', args: {op: 'codex-02', base: 'v2', text: draft}
    }
  };
  const recovery = {
    label: 'Aperçu', title: 'Vérifiez la future v4',
    text: 'Vous relisez v3 et y ajoutez uniquement la ligne retrouvée dans v2. La note partagée reste en v3 jusqu’à votre confirmation.',
    actor: 'codex', claude: 'Ajout en v2', codex: 'Relit v3', tool: 'read',
    choices: [
      ['restore', 'check', 'Créer la v4', 'Enregistrer les deux lignes'],
      ['cancel', 'close', 'Annuler', 'Garder la note en v3']
    ]
  };
  const restored = {
    label: 'Récupération', title: 'La v4 conserve les deux ports',
    text: 'La v4 reprend votre correction de v3 pour l’interface (5173) et la ligne de Claude Code pour l’API (9000). Comparez les quatre versions dans l’historique.',
    actor: 'codex', claude: 'API retrouvée', codex: 'Publie v4',
    tool: 'replace', finished: true, restored: true, canVerify: true
  };
  const verification = {
    label: 'Vérification', title: 'Claude Code peut reprendre ses tests',
    text: 'À sa prochaine lecture, Claude Code retrouve les deux ports à utiliser pour ses tests, 5173 et 9000. Cette lecture ne crée aucune révision.',
    actor: 'claude', codex: 'Correction publiée', tool: 'read', finished: true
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

  function showHistory(revisions, recoverable) {
    const list = $('.versions', story);
    const preview = $('#revision-preview');
    preview.hidden = true;
    preview.replaceChildren();
    list.replaceChildren();
    $('.total', story).textContent = revisions.length + (revisions.length === 1 ? ' révision' : ' révisions');
    for (const revision of revisions) {
      const source = recoverable && revision.tool === 'append';
      const button = el('button');
      button.append(el('b', revision.id), el('span', revision.author));
      button.setAttribute('aria-expanded', 'false');
      button.setAttribute('aria-controls', preview.id);
      button.setAttribute('aria-label', 'Consulter ' + revision.id + ' de ' + revision.author);
      if (source) button.classList.add('recoverable');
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
        if (source) {
          const note = $('code', preview);
          // La version reconstituée inclut l’ancien port. Seul le texte de
          // l’événement append, saut de ligne compris, servira à la récupération.
          note.replaceChildren(revision.text.slice(0, -revision.event.length), el('mark', revision.event));
          const recover = el('button', 'Récupérer la ligne API', 'recover-line');
          recover.prepend(icon('arrow'));
          recover.onclick = () => {
            steps = [...steps, {...recovery, source: revision}];
            seek(steps.length - 1);
          };
          preview.append(recover);
        }
        preview.scrollIntoView({block: 'nearest'});
      };
      list.append(button);
    }
  }

  const progress = $('.story-steps', story);
  const stages = [...intro, review, {label: 'Résultat'}, verification];
  // Le parcours avec récupération ajoute un aperçu et une écriture.
  const buttons = Array.from({length: stages.length + 2}, (_, i) => {
    const button = el('button');
    button.append(el('b', i + 1), el('span'));
    button.onclick = () => seek(i);
    progress.append(button);
    return button;
  });

  function show(i) {
    index = i;
    const step = steps[i];
    const {actor, tool, args, choices, finished, source} = step;
    const {revisions, conflict} = replay();
    const current = revisions.at(-1);
    const corrected = current.text.includes('5173');
    const hasAPI = current.text.includes(extra);
    story.dataset.stage = step.label;
    story.classList.toggle('refused', conflict);
    story.classList.toggle('corrected', corrected && tool === 'replace' && !step.restored);
    story.classList.toggle('omitted', !!step.recoverable);
    story.classList.toggle('restored', !!step.restored);
    buttons.forEach((b, n) => {
      const stage = steps[n] || (!finished && stages[n]);
      b.hidden = !stage;
      b.removeAttribute('aria-current');
      if (!stage) return;
      const {label} = stage;
      b.setAttribute('aria-label', 'Étape ' + (n + 1) + ' · ' + label);
      $('span', b).textContent = label;
      if (i === n) b.setAttribute('aria-current', 'step');
      b.disabled = !steps[n];
    });
    for (const agent of ['claude', 'codex']) {
      const node = $('.actor.' + agent, story);
      node.classList.toggle('speaking', agent === actor);
      $('span', node).textContent = step[agent] || 'Lit ' + current.id;
    }
    $('.store b', story).textContent = current.id;
    $('.interface b', story).textContent = corrected ? '5173' : '3000';
    $('.note del', story).hidden = !story.classList.contains('corrected');
    $('.backend', story).style.visibility = hasAPI ? 'visible' : 'hidden';
    for (const rail of all('.rail', story)) {
      rail.replaceChildren();
      rail.removeAttribute('data-way');
    }
    if (actor) {
      const rail = $('.from-' + actor, story);
      const toRight = tool === 'read' || step.response ? actor === 'codex' : actor === 'claude';
      rail.dataset.way = conflict ? 'refused' : toRight ? 'right' : 'left';
      const packet = el('span', '', 'packet');
      packet.append(icon('paper'));
      rail.append(packet);
      if (conflict) rail.append(icon('close'));
    }
    const plan = $('#recovery-plan');
    plan.hidden = !source;
    if (source) {
      $('.kept code', plan).textContent = current.text.split('\n').slice(1).join('\n');
      $('.added code', plan).textContent = source.event.trim();
    }
    const decisions = $('.decisions', story);
    decisions.replaceChildren();
    for (const [action, symbol, label, caption] of choices || []) {
      const button = el('button');
      button.dataset.action = action;
      button.append(icon(symbol), el('strong', label), el('span', caption));
      button.onclick = () => choose(action);
      decisions.append(button);
    }
    showHistory(revisions, step.recoverable);
    $('details', story).hidden = !tool && !step.response;
    $('summary span', story).textContent = step.response ? 'Voir la réponse MCP' : 'Voir l’appel MCP';
    if (step.response) {
      $('summary code', story).textContent = 'knowledge_replace';
      $('#arguments-demo').textContent = JSON.stringify({
        error: 'stale revision…', current: {id: current.id, text: current.text}
      }, null, 2);
      $('details p', story).textContent = 'Extrait du texte de l’erreur. Si la note est absente ou tronquée, Codex appelle knowledge_read.';
    } else if (tool) {
      $('summary code', story).textContent = 'knowledge_' + tool;
      $('#arguments-demo').textContent = JSON.stringify({
        space: 'demo', page: 'projets/atlas', block: 'ports-locaux', ...args
      }, null, 2);
      $('details p', story).textContent = conflict
        ? 'Erreur MCP « stale revision » avec la note v2. L’équivalent en HTTP est le statut 409. Aucune révision créée.'
        : tool === 'read' ? 'Note lue · current.id = ' + current.id
          : 'Écriture acceptée · events[0].id = ' + current.id;
    }
    updateControls();
    if (!timer && (choices || finished)) {
      $('.narration h2', story).focus({preventScroll: true});
      if ($('.revisions', story).getBoundingClientRect().bottom > window.innerHeight ||
          $('.scene', story).getBoundingClientRect().top < 0) {
        story.scrollIntoView({block: 'start'});
      }
    }
  }

  function choose(action) {
    if (action === 'read') steps = [...intro, review];
    else if (action === 'verify') steps = [...steps, verification];
    else if (action === 'cancel') return seek(index - 1);
    else if (action === 'restore') {
      const current = replay().revisions.at(-1);
      const args = {op: 'codex-03', base: current.id, text: current.text + steps[index].source.event};
      steps = [...steps, {...restored, args}];
    } else steps = [...steps, {label: 'Résultat', finished: true, ...outcomes[action]}];
    show(steps.length - 1);
  }

  function updateControls() {
    const step = steps[index];
    const narration = (timer && step.guide) || step;
    const deciding = !timer && step.choices;
    $('.counter', story).textContent = deciding ? 'À vous' : step.finished && !timer ? 'Bilan' : 'Étape ' + (index + 1);
    $('.narration h2', story).textContent = narration.title;
    $('.narration p', story).textContent = narration.text;
    $('.decisions', story).hidden = !deciding;
    story.classList.toggle('playing', !!timer);
    auto.hidden = !!step.source;
    $('use', auto).setAttribute('href', timer ? '#pause' : step.finished ? '#sync' : '#play');
    $('span', auto).textContent = timer ? 'Pause' : step.finished ? 'Rejouer' : deciding ? 'Voir la suite' : 'Lecture auto';
    back.disabled = index === 0;
    forward.hidden = !!step.choices || (step.finished && !step.canVerify) || !!timer;
    $('span', forward).textContent = step.canVerify ? 'Faire lire la note à Claude Code' : 'Suivant';
    jump.hidden = !!deciding;
    jump.textContent = timer ? 'Prendre la main' : step.finished ? 'Essayer un autre choix' : 'Aller au conflit';
  }
  function playback(playing) {
    clearInterval(timer);
    timer = null;
    if (playing) {
      timer = setInterval(() => {
        const step = steps[index];
        if (step.guide) choose(step.guide.action);
        else if (step.canVerify) choose('verify');
        else show(index + 1);
        if (steps[index].finished && !steps[index].canVerify) playback(false);
      }, duration);
    }
    updateControls();
  }
  function seek(i) {
    if (i < 0 || i >= steps.length) return;
    playback(false);
    if (i <= conflictIndex) steps = intro;
    else steps = steps.slice(0, i + 1);
    show(i);
  }
  back.onclick = () => seek(index - 1);
  forward.onclick = () => steps[index].canVerify ? choose('verify') : seek(index + 1);
  jump.onclick = () => seek(timer && steps[index].guide ? index : conflictIndex);
  auto.onclick = () => !timer && steps[index].finished ? seek(0) : playback(!timer);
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
