(() => {
  'use strict';

  const app = () => window.go?.main?.App;
  const RECENT_KEY = 'fr_recent_v1';
  const EU_PREVIEW_LIMIT = 8;
  const SVG_NS = 'http://www.w3.org/2000/svg';

  const state = {
    view: 'launch', // 'launch' | 'status' | 'picker' | 'sheet'
    result: null,
    activeProduct: null,
    selectedAudience: '',
    selectedSize: '',
    selectedColor: '',
    selectedPack: '',
    sortBy: 'total', // 'total' | 'unit'
    euResult: null,
    selectedEUMarket: '',
    euShowAll: false,
    roBestForEU: null,
    unsizedTouched: false,
    unpricedTouched: false,
    outliersTouched: false,
    hasEnvOrSavedKey: false,
    serperKey: '',
    searchSeq: 0,
    euSeq: 0,
  };

  const el = {
    backBtn: document.getElementById('back-btn'),
    topbarSearchForm: document.getElementById('topbar-search-form'),
    topbarSearchInput: document.getElementById('topbar-search-input'),
    topbarSuggest: document.getElementById('topbar-suggest'),
    keyBtn: document.getElementById('key-btn'),
    keyDot: document.getElementById('key-dot'),

    viewLaunch: document.getElementById('view-launch'),
    viewStatus: document.getElementById('view-status'),
    viewPicker: document.getElementById('view-picker'),
    viewSheet: document.getElementById('view-sheet'),

    searchForm: document.getElementById('search-form'),
    searchInput: document.getElementById('search-input'),
    searchClear: document.getElementById('search-clear'),
    searchSuggest: document.getElementById('search-suggest'),
    recentItems: document.getElementById('recent-items'),
    noKeyHint: document.getElementById('no-key-hint'),
    hintKeyBtn: document.getElementById('hint-key-btn'),
    launchError: document.getElementById('launch-error'),
    statusText: document.getElementById('status-text'),

    pickerCorrection: document.getElementById('picker-correction'),
    pickerQuery: document.getElementById('picker-query'),
    pickerCount: document.getElementById('picker-count'),
    pickerRefreshBtn: document.getElementById('picker-refresh-btn'),
    pickerList: document.getElementById('picker-list'),

    sheetCorrection: document.getElementById('sheet-correction'),
    sheetHero: document.getElementById('sheet-hero'),
    heroPad: document.getElementById('hero-pad'),
    sheetTitle: document.getElementById('sheet-title'),
    sheetMeta: document.getElementById('sheet-meta'),
    checkEuBtn: document.getElementById('check-eu-btn'),
    sheetRefreshBtn: document.getElementById('sheet-refresh-btn'),

    filterBar: document.getElementById('filter-bar'),
    audienceGroup: document.getElementById('audience-group'),
    audienceStrip: document.getElementById('audience-strip'),
    sizeGroup: document.getElementById('size-group'),
    sizeStrip: document.getElementById('size-strip'),
    colorGroup: document.getElementById('color-group'),
    colorStrip: document.getElementById('color-strip'),
    packGroup: document.getElementById('pack-group'),
    packStrip: document.getElementById('pack-strip'),
    sortGroup: document.getElementById('sort-group'),
    sortStrip: document.getElementById('sort-strip'),

    spotlightSlot: document.getElementById('spotlight-slot'),
    offerList: document.getElementById('offer-list'),
    offerEmpty: document.getElementById('offer-empty'),

    unsizedSection: document.getElementById('unsized-section'),
    unsizedSummary: document.getElementById('unsized-summary'),
    unsizedList: document.getElementById('unsized-list'),
    unpricedSection: document.getElementById('unpriced-section'),
    unpricedSummary: document.getElementById('unpriced-summary'),
    unpricedList: document.getElementById('unpriced-list'),
    outliersSection: document.getElementById('outliers-section'),
    outliersSummary: document.getElementById('outliers-summary'),
    outliersList: document.getElementById('outliers-list'),

    euSection: document.getElementById('eu-section'),
    euFxNote: document.getElementById('eu-fx-note'),
    euMarketStrip: document.getElementById('eu-market-strip'),
    euList: document.getElementById('eu-list'),
    euMoreBtn: document.getElementById('eu-more-btn'),

    sheetFooter: document.getElementById('sheet-footer'),
    noiseNote: document.getElementById('noise-note'),

    keyDialog: document.getElementById('key-dialog'),
    keyForm: document.getElementById('key-form'),
    keyCloseBtn: document.getElementById('key-close-btn'),
    keyCancelBtn: document.getElementById('key-cancel-btn'),
    keyStatus: document.getElementById('key-status'),
    keyInput: document.getElementById('key-input'),
    keyError: document.getElementById('key-error'),
  };

  function fmtNum(n) {
    return Number(n || 0).toLocaleString('en-US', {
      minimumFractionDigits: 2,
      maximumFractionDigits: 2,
    });
  }

  function formatFeeValue(fee) {
    const num = Number(fee);
    if (!Number.isFinite(num) || num <= 0) return '';
    return Number.isInteger(num) ? String(num) : fmtNum(num);
  }

  function isValidImgUrl(raw) {
    return typeof raw === 'string' && /^https?:\/\//i.test(raw.trim());
  }

  function initialsFrom(label) {
    const words = String(label || '')
      .replace(/[^a-zA-Z0-9 ]+/g, ' ')
      .trim()
      .split(/\s+/)
      .filter(Boolean);
    if (words.length >= 2) return (words[0][0] + words[1][0]).toUpperCase();
    if (words.length === 1) return words[0].slice(0, 2).toUpperCase();
    return 'FR';
  }

  function uniqueValidUrls(candidates) {
    const seen = new Set();
    const out = [];
    for (const raw of candidates) {
      if (!isValidImgUrl(raw)) continue;
      const clean = raw.trim();
      if (!seen.has(clean)) {
        seen.add(clean);
        out.push(clean);
      }
    }
    return out;
  }

  function populateThumbPad(pad, candidates, label, eager) {
    pad.replaceChildren();
    pad.classList.remove('is-loading', 'is-fallback');
    const urls = uniqueValidUrls(candidates);

    const showFallback = () => {
      pad.classList.remove('is-loading');
      pad.classList.add('is-fallback');
      pad.replaceChildren();
      const span = document.createElement('span');
      span.className = 'thumb-fallback';
      span.textContent = initialsFrom(label);
      pad.append(span);
    };

    if (urls.length === 0) {
      showFallback();
      return;
    }

    pad.classList.add('is-loading');
    const img = document.createElement('img');
    img.alt = '';
    img.referrerPolicy = 'no-referrer';
    img.decoding = 'async';
    img.loading = eager ? 'eager' : 'lazy';

    let idx = 0;
    const markLoaded = () => {
      pad.classList.remove('is-loading');
      img.classList.add('is-loaded');
    };

    img.addEventListener('load', markLoaded);
    img.addEventListener('error', () => {
      idx += 1;
      if (idx < urls.length) {
        img.src = urls[idx];
      } else {
        showFallback();
      }
    });

    img.src = urls[0];
    pad.append(img);
    if (img.complete && img.naturalWidth > 0) {
      markLoaded();
    }
  }

  function createSvgEl(tag, attrs) {
    const node = document.createElementNS(SVG_NS, tag);
    Object.entries(attrs).forEach(([k, v]) => node.setAttribute(k, v));
    return node;
  }

  function createSvgIcon(kind) {
    const svg = createSvgEl('svg', {
      width: '13',
      height: '13',
      viewBox: '0 0 16 16',
      fill: 'none',
      'aria-hidden': 'true',
      class: 'ship-icon',
    });

    if (kind === 'check-truck') {
      svg.append(
        createSvgEl('circle', {
          cx: '8',
          cy: '8',
          r: '6.25',
          stroke: 'currentColor',
          'stroke-width': '1.4',
        }),
        createSvgEl('path', {
          d: 'M5.4 8.1l1.75 1.75 3.45-3.6',
          stroke: 'currentColor',
          'stroke-width': '1.45',
          'stroke-linecap': 'round',
          'stroke-linejoin': 'round',
        })
      );
    } else if (kind === 'dashed-info') {
      svg.append(
        createSvgEl('circle', {
          cx: '8',
          cy: '8',
          r: '6.25',
          stroke: 'currentColor',
          'stroke-width': '1.3',
          'stroke-dasharray': '2.4 2',
        }),
        createSvgEl('path', {
          d: 'M8 7.3v3.3',
          stroke: 'currentColor',
          'stroke-width': '1.4',
          'stroke-linecap': 'round',
        }),
        createSvgEl('circle', {
          cx: '8',
          cy: '5.1',
          r: '0.8',
          fill: 'currentColor',
        })
      );
    } else {
      svg.append(
        createSvgEl('circle', {
          cx: '7',
          cy: '7',
          r: '4.5',
          stroke: 'currentColor',
          'stroke-width': '1.4',
        }),
        createSvgEl('path', {
          d: 'M10.4 10.4 13.5 13.5',
          stroke: 'currentColor',
          'stroke-width': '1.4',
          'stroke-linecap': 'round',
        })
      );
    }
    return svg;
  }

  function resolveShippingHint(offer) {
    const hint = offer?.shippingHint;
    if (hint === 'free' || hint === 'courier' || hint === 'marketplace' || hint === 'unknown') {
      return hint;
    }
    if (offer?.shippingKnown) {
      return Number(offer.shippingFee) > 0 ? 'courier' : 'free';
    }
    return 'unknown';
  }

  function buildShippingCue(offer) {
    const hint = resolveShippingHint(offer);
    const wrap = document.createElement('span');
    wrap.className = `ship-cue is-${hint}`;

    if (hint === 'free') {
      wrap.title = 'Full price — free courier';
      wrap.append(createSvgIcon('check-truck'));
      const lbl = document.createElement('span');
      lbl.textContent = 'Free';
      wrap.append(lbl);
    } else if (hint === 'courier') {
      const feeStr = offer.shippingFee != null ? formatFeeValue(offer.shippingFee) : '';
      wrap.title = feeStr ? `Full price incl. ${feeStr} RON courier` : 'Full price incl. courier';
      wrap.append(createSvgIcon('check-truck'));
      const lbl = document.createElement('span');
      lbl.textContent = feeStr ? `incl. ${feeStr} ship` : 'incl. ship';
      wrap.append(lbl);
    } else if (hint === 'marketplace') {
      const tip = 'Marketplace seller — shipping varies at checkout';
      wrap.title = tip;
      wrap.setAttribute('aria-label', tip);
      wrap.append(createSvgIcon('dashed-info'));
      const lbl = document.createElement('span');
      lbl.textContent = 'Marketplace';
      wrap.append(lbl);
    } else {
      const tip = 'Shipping not listed — item price only';
      wrap.title = tip;
      wrap.setAttribute('aria-label', tip);
      wrap.append(createSvgIcon('dashed-info'));
    }

    return wrap;
  }

  function appendPriceText(elTarget, offer) {
    const prefix = offer.totalSuffix === '~' ? '~' : '';
    elTarget.append(document.createTextNode(`${prefix}${fmtNum(offer.total)} RON`));
  }

  function loadRecent() {
    try {
      const parsed = JSON.parse(localStorage.getItem(RECENT_KEY) || '[]');
      return Array.isArray(parsed) ? parsed.filter((x) => typeof x === 'string' && x.trim().length >= 2).slice(0, 4) : [];
    } catch {
      return [];
    }
  }

  function saveRecent(query) {
    const q = String(query || '').trim();
    if (q.length < 2) return;
    const next = [q, ...loadRecent().filter((item) => item.toLowerCase() !== q.toLowerCase())].slice(0, 4);
    try {
      localStorage.setItem(RECENT_KEY, JSON.stringify(next));
    } catch {
      // Ignore storage quota errors.
    }
    renderRecent();
  }

  function renderRecent() {
    const items = loadRecent();
    el.recentItems.replaceChildren();
    if (items.length === 0) {
      el.recentItems.classList.add('hidden');
      return;
    }
    items.forEach((q) => {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'recent-pill';
      btn.textContent = q;
      btn.addEventListener('click', () => runSearch(q, false));
      el.recentItems.append(btn);
    });
    el.recentItems.classList.remove('hidden');
  }

  const suggestControllers = [];

  function closeAllSuggests() {
    suggestControllers.forEach((c) => c.close());
  }

  function attachAutocomplete(inputEl, formEl, popoverEl) {
    let timer = null;
    let reqSeq = 0;
    let items = [];
    let activeIdx = -1;
    let blurTimer = null;

    const close = () => {
      if (timer) {
        clearTimeout(timer);
        timer = null;
      }
      if (blurTimer) {
        clearTimeout(blurTimer);
        blurTimer = null;
      }
      reqSeq += 1;
      items = [];
      activeIdx = -1;
      popoverEl.replaceChildren();
      popoverEl.classList.add('hidden');
      inputEl.setAttribute('aria-expanded', 'false');
    };

    const updateActive = () => {
      const children = popoverEl.querySelectorAll('.suggest-item');
      children.forEach((node, idx) => {
        const active = idx === activeIdx;
        node.classList.toggle('is-active', active);
        node.setAttribute('aria-selected', active ? 'true' : 'false');
      });
    };

    const selectSuggestion = (text) => {
      close();
      inputEl.value = text;
      syncClearBtn();
      runSearch(text, false);
    };

    const renderSuggestions = (list) => {
      popoverEl.replaceChildren();
      items = Array.isArray(list) ? list.filter((s) => typeof s === 'string' && s.trim()) : [];
      activeIdx = -1;
      if (items.length === 0 || document.activeElement !== inputEl) {
        popoverEl.classList.add('hidden');
        inputEl.setAttribute('aria-expanded', 'false');
        return;
      }
      items.forEach((s, idx) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'suggest-item';
        btn.setAttribute('role', 'option');
        btn.setAttribute('aria-selected', 'false');

        const icon = document.createElement('span');
        icon.className = 'suggest-icon';
        icon.append(createSvgIcon('search'));

        const txt = document.createElement('span');
        txt.className = 'suggest-text';
        txt.textContent = s;

        btn.append(icon, txt);
        btn.addEventListener('mouseenter', () => {
          activeIdx = idx;
          updateActive();
        });
        btn.addEventListener('mousedown', (e) => {
          e.preventDefault();
          if (blurTimer) {
            clearTimeout(blurTimer);
            blurTimer = null;
          }
          selectSuggestion(s);
        });
        popoverEl.append(btn);
      });
      popoverEl.classList.remove('hidden');
      inputEl.setAttribute('aria-expanded', 'true');
    };

    inputEl.addEventListener('input', () => {
      if (timer) clearTimeout(timer);
      if (blurTimer) {
        clearTimeout(blurTimer);
        blurTimer = null;
      }
      const q = inputEl.value.trim();
      if (q.length < 3 || !app()?.Suggest) {
        close();
        return;
      }
      const mySeq = ++reqSeq;
      timer = setTimeout(async () => {
        try {
          const res = await app().Suggest(q);
          if (mySeq !== reqSeq) return;
          if (!Array.isArray(res) || res.length === 0) {
            close();
            return;
          }
          renderSuggestions(res);
        } catch {
          if (mySeq === reqSeq) close();
        }
      }, 200);
    });

    inputEl.addEventListener('keydown', (e) => {
      const isOpen = !popoverEl.classList.contains('hidden') && items.length > 0;
      if (!isOpen) return;

      if (e.key === 'ArrowDown') {
        e.preventDefault();
        activeIdx = activeIdx < items.length - 1 ? activeIdx + 1 : 0;
        updateActive();
      } else if (e.key === 'ArrowUp') {
        e.preventDefault();
        activeIdx = activeIdx > 0 ? activeIdx - 1 : items.length - 1;
        updateActive();
      } else if (e.key === 'Enter' && activeIdx >= 0 && activeIdx < items.length) {
        e.preventDefault();
        selectSuggestion(items[activeIdx]);
      } else if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        close();
      }
    });

    inputEl.addEventListener('blur', () => {
      blurTimer = setTimeout(() => {
        close();
      }, 120);
    });

    formEl.addEventListener('submit', () => {
      close();
    });

    suggestControllers.push({ close });
    return { close };
  }

  function showView(name) {
    closeAllSuggests();
    state.view = name;
    document.body.classList.toggle('view-launch', name === 'launch');

    el.viewLaunch.classList.toggle('hidden', name !== 'launch');
    el.viewStatus.classList.toggle('hidden', name !== 'status');
    el.viewPicker.classList.toggle('hidden', name !== 'picker');
    el.viewSheet.classList.toggle('hidden', name !== 'sheet');

    const onLaunch = name === 'launch';
    el.backBtn.classList.toggle('hidden', onLaunch);
    el.topbarSearchForm.classList.toggle('hidden', onLaunch);

    if (name === 'sheet' && state.result && state.result.products.length > 1) {
      el.backBtn.textContent = `← ${state.result.products.length} models`;
    } else {
      el.backBtn.textContent = '← Search';
    }
  }

  function updateKeyIndicators(hasKey) {
    state.hasEnvOrSavedKey = Boolean(hasKey);
    el.keyDot.classList.toggle('hidden', Boolean(hasKey));
    el.noKeyHint.classList.toggle('hidden', Boolean(hasKey));
  }

  function syncClearBtn() {
    el.searchClear.classList.toggle('hidden', el.searchInput.value.length === 0);
  }

  function openExternal(rawUrl) {
    if (!isValidImgUrl(rawUrl)) return;
    const clean = rawUrl.trim();
    if (app()?.OpenURL) {
      app().OpenURL(clean).catch(() => {});
    } else {
      window.open(clean, '_blank', 'noopener,noreferrer');
    }
  }

  function selectProductGroup(group) {
    state.activeProduct = group;
    state.selectedAudience = '';
    state.selectedSize = '';
    state.selectedColor = '';
    state.selectedPack = '';
    state.sortBy = 'total';
    state.unsizedTouched = false;
    state.unpricedTouched = false;
    state.outliersTouched = false;
    state.euResult = null;
    state.selectedEUMarket = '';
    state.euShowAll = false;
    state.euSeq += 1;
    el.checkEuBtn.textContent = 'Check EU';
    el.checkEuBtn.disabled = false;

    renderSheet();
    showView('sheet');
    window.scrollTo(0, 0);
  }

  function renderCorrectionBanner(bannerEl, res) {
    bannerEl.replaceChildren();
    const corrected = typeof res?.correctedQuery === 'string' ? res.correctedQuery.trim() : '';
    if (!corrected) {
      bannerEl.classList.add('hidden');
      return;
    }
    bannerEl.append(document.createTextNode('Showing results for "'));
    const strong = document.createElement('strong');
    strong.textContent = corrected;
    bannerEl.append(strong, document.createTextNode('"'));
    bannerEl.classList.remove('hidden');
  }

  function buildGroupMetaText(group) {
    const parts = [];
    if (group.audiences?.length) {
      parts.push(group.audiences.map((a) => a[0].toUpperCase() + a.slice(1)).join(' / '));
    }
    if (group.sizes?.length) {
      parts.push(group.sizes.length > 4 ? `${group.sizes.length} sizes` : `EU ${group.sizes.join(', ')}`);
    }
    parts.push(`${group.storeCount} ${group.storeCount === 1 ? 'store' : 'stores'}`);
    return parts.join(' · ');
  }

  function renderPicker() {
    const res = state.result;
    if (!res) return;

    renderCorrectionBanner(el.pickerCorrection, res);
    el.pickerQuery.textContent = res.correctedQuery || res.query;
    el.pickerCount.textContent = `${res.products.length} ${res.products.length === 1 ? 'model' : 'models'}`;
    el.pickerList.replaceChildren();

    const groups = res.products;
    const withImage = groups.filter((g) => isValidImgUrl(g.imageUrl)).length;
    const useListFallback = groups.length > 0 && withImage * 2 < groups.length;

    el.pickerList.classList.toggle('is-list', useListFallback);
    el.pickerList.classList.toggle('is-pair', !useListFallback && groups.length === 2);

    if (useListFallback) {
      groups.forEach((group, idx) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = `model-list-row${withImage === 0 ? ' no-thumb' : ''}`;
        btn.style.setProperty('--i', String(idx));

        if (withImage > 0) {
          const pad = document.createElement('div');
          pad.className = 'model-list-pad thumb-pad';
          const offerImgs = Array.isArray(group.offers) ? group.offers.map((o) => o.imageUrl) : [];
          populateThumbPad(pad, [group.imageUrl, ...offerImgs], group.displayName, idx < 6);
          btn.append(pad);
        }

        const main = document.createElement('div');
        main.className = 'model-list-main';
        const title = document.createElement('span');
        title.className = 'store-name';
        title.textContent = group.displayName;
        const meta = document.createElement('span');
        meta.className = 'model-meta';
        meta.textContent = buildGroupMetaText(group);
        main.append(title, meta);

        const right = document.createElement('div');
        right.className = 'model-list-right';
        const price = document.createElement('span');
        price.className = 'total-val';
        price.textContent = `from ${fmtNum(group.minPrice)} RON`;
        right.append(price);

        btn.append(main, right);
        btn.addEventListener('click', () => selectProductGroup(group));
        el.pickerList.append(btn);
      });
      return;
    }

    groups.forEach((group, idx) => {
      const card = document.createElement('button');
      card.type = 'button';
      card.className = 'model-card';
      card.style.setProperty('--i', String(idx));

      const pad = document.createElement('div');
      pad.className = 'model-pad thumb-pad';
      const offerImgs = Array.isArray(group.offers) ? group.offers.map((o) => o.imageUrl) : [];
      populateThumbPad(pad, [group.imageUrl, ...offerImgs], group.displayName, idx < 6);

      const caption = document.createElement('div');
      caption.className = 'model-caption';

      const title = document.createElement('span');
      title.className = 'model-title';
      title.textContent = group.displayName;

      const meta = document.createElement('span');
      meta.className = 'model-meta';
      meta.textContent = buildGroupMetaText(group);

      const price = document.createElement('div');
      price.className = 'model-price';
      const fromLbl = document.createElement('span');
      fromLbl.className = 'model-from';
      fromLbl.textContent = 'from';
      const amt = document.createElement('span');
      amt.className = 'model-amount';
      amt.textContent = `${fmtNum(group.minPrice)} RON`;
      price.append(fromLbl, amt);

      caption.append(title, meta, price);
      card.append(pad, caption);
      card.addEventListener('click', () => selectProductGroup(group));
      el.pickerList.append(card);
    });
  }

  function buildOfferSubParts(offer, showSelectedSize) {
    const subLow = String(offer.subtitle || '').toLowerCase();
    const containsSub = (val) => {
      const clean = String(val || '').trim().toLowerCase();
      return clean.length > 0 && subLow.includes(clean);
    };

    const subBits = [];
    if (offer.audience && !containsSub(offer.audience)) {
      subBits.push(offer.audience[0].toUpperCase() + offer.audience.slice(1));
    }
    if (showSelectedSize) {
      if (!containsSub(showSelectedSize)) {
        subBits.push(`EU ${showSelectedSize}`);
      }
    } else if (Array.isArray(offer.sizes) && offer.sizes.length > 0) {
      if (offer.sizes.length > 3) {
        subBits.push(`${offer.sizes.length} sizes`);
      } else if (!(offer.sizes.length === 1 && containsSub(offer.sizes[0]))) {
        subBits.push(`EU ${offer.sizes.join(', ')}`);
      }
    }
    if (offer.color && !containsSub(offer.color)) {
      subBits.push(offer.color);
    }
    if (offer.packLabel && !containsSub(offer.packLabel)) {
      subBits.push(offer.packLabel);
    }
    if (offer.variantNote && !containsSub(offer.variantNote)) {
      subBits.push(offer.variantNote);
    }
    if (offer.unitPriceLabel && !containsSub(offer.unitPriceLabel)) {
      subBits.push(offer.unitPriceLabel);
    }
    return subBits;
  }

  function makeSpotlightCard(offer, options) {
    const { showSelectedSize, showThumb } = options;
    const card = document.createElement('button');
    card.type = 'button';
    card.className = 'spotlight-card';
    if (offer.title) card.title = offer.title;

    const left = document.createElement('div');
    left.className = 'spotlight-left';

    if (showThumb) {
      const pad = document.createElement('div');
      pad.className = 'spotlight-pad thumb-pad';
      populateThumbPad(pad, [offer.imageUrl], offer.storeName, true);
      left.append(pad);
    }

    const info = document.createElement('div');
    info.className = 'spotlight-info';

    const head = document.createElement('div');
    head.className = 'spotlight-head';

    const store = document.createElement('span');
    store.className = 'spotlight-store';
    store.textContent = offer.storeName;
    head.append(store);

    const badge = document.createElement('span');
    badge.className = 'badge-pill is-best';
    badge.textContent = 'Best price';
    head.append(badge);

    if (offer.linkType && offer.linkType !== 'store') {
      const cue = document.createElement('span');
      cue.className = 'cue-tag';
      cue.textContent = offer.linkType === 'google' ? 'Google ↗' : 'Search ↗';
      head.append(cue);
    }

    info.append(head);

    if (offer.subtitle) {
      const subtitleEl = document.createElement('span');
      subtitleEl.className = 'spotlight-subtitle';
      subtitleEl.textContent = offer.subtitle;
      info.append(subtitleEl);
    }

    const subBits = buildOfferSubParts(offer, showSelectedSize);
    if (subBits.length > 0) {
      const sub = document.createElement('span');
      sub.className = 'spotlight-sub';
      sub.textContent = subBits.join(' · ');
      info.append(sub);
    }

    left.append(info);

    const right = document.createElement('div');
    right.className = 'spotlight-right';

    const pricing = document.createElement('div');
    pricing.className = 'spotlight-pricing';
    const total = document.createElement('span');
    total.className = 'spotlight-total';
    appendPriceText(total, offer);

    const shipLine = document.createElement('span');
    shipLine.className = 'breakdown';
    shipLine.append(buildShippingCue(offer));

    pricing.append(total, shipLine);

    const cta = document.createElement('span');
    cta.className = 'spotlight-cta';
    cta.textContent = 'Open ↗';

    right.append(pricing, cta);
    card.append(left, right);
    card.addEventListener('click', () => openExternal(offer.url));
    return card;
  }

  function makeOfferRow(offer, options) {
    const { showSelectedSize, bestKnownTotal, showThumb, index, isBestVerified, isUnitSort } = options;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'offer-row';
    btn.style.setProperty('--i', String(index || 0));
    if (offer.title) btn.title = offer.title;

    if (showThumb) {
      const pad = document.createElement('div');
      pad.className = 'offer-pad thumb-pad';
      populateThumbPad(pad, [offer.imageUrl], offer.storeName, false);
      btn.append(pad);
    }

    const merchant = document.createElement('div');
    merchant.className = 'row-merchant';

    const primary = document.createElement('div');
    primary.className = 'row-primary';

    const nameEl = document.createElement('span');
    nameEl.className = 'store-name';
    nameEl.textContent = offer.storeName;
    primary.append(nameEl);

    if (isBestVerified) {
      const verifiedBadge = document.createElement('span');
      verifiedBadge.className = 'badge-pill is-best';
      verifiedBadge.textContent = 'Best verified';
      primary.append(verifiedBadge);
    }

    if (offer.linkType === 'store') {
      const cue = document.createElement('span');
      cue.className = 'cue-arrow';
      cue.textContent = '↗';
      primary.append(cue);
    } else if (offer.linkType) {
      const cue = document.createElement('span');
      cue.className = 'cue-tag';
      cue.textContent = offer.linkType === 'google' ? 'Google ↗' : 'Search ↗';
      primary.append(cue);
    }

    if (offer.inStock === false) {
      const oos = document.createElement('span');
      oos.className = 'badge-pill is-danger';
      oos.textContent = 'Out of stock';
      primary.append(oos);
    }
    merchant.append(primary);

    if (offer.subtitle) {
      const subtitleEl = document.createElement('span');
      subtitleEl.className = 'row-subtitle';
      subtitleEl.textContent = offer.subtitle;
      merchant.append(subtitleEl);
    }

    const subBits = buildOfferSubParts(offer, showSelectedSize);
    if (subBits.length > 0) {
      const sub = document.createElement('span');
      sub.className = 'row-sub';
      sub.textContent = subBits.join(' · ');
      merchant.append(sub);
    }

    const delta = document.createElement('span');
    delta.className = 'row-delta';
    if (isUnitSort || !offer.shippingKnown || bestKnownTotal === null || isBestVerified || offer.inStock === false) {
      delta.classList.add('is-muted');
      delta.textContent = '—';
    } else {
      const diff = offer.total - bestKnownTotal;
      if (Math.abs(diff) < 0.005) {
        delta.textContent = 'Same';
      } else {
        delta.textContent = `+${fmtNum(diff)} RON`;
      }
    }

    const right = document.createElement('div');
    right.className = 'row-price';

    const total = document.createElement('span');
    total.className = 'total-val';
    appendPriceText(total, offer);

    const bd = document.createElement('span');
    bd.className = 'breakdown';
    bd.append(buildShippingCue(offer));
    right.append(total, bd);

    btn.append(merchant, delta, right);
    btn.addEventListener('click', () => openExternal(offer.url));
    return btn;
  }

  function renderChipGroup(groupEl, stripEl, items, activeValue, onSelect) {
    stripEl.replaceChildren();
    items.forEach((it) => {
      const b = document.createElement('button');
      b.type = 'button';
      b.className = `chip${activeValue === it.id ? ' is-active' : ''}`;
      b.textContent = it.label;
      b.addEventListener('click', () => onSelect(it.id));
      stripEl.append(b);
    });
    groupEl.classList.remove('hidden');
  }

  function renderStrips(group, showSort) {
    const audiences = Array.isArray(group.audiences) ? group.audiences : [];
    const showAud = audiences.length > 1 || (audiences.length === 1 && (group.offers || []).some((o) => !o.audience));
    if (showAud) {
      renderChipGroup(
        el.audienceGroup,
        el.audienceStrip,
        [{ id: '', label: 'All' }, ...audiences.map((a) => ({ id: a, label: a[0].toUpperCase() + a.slice(1) }))],
        state.selectedAudience,
        (id) => {
          state.selectedAudience = id;
          renderSheet();
        }
      );
    } else {
      el.audienceStrip.replaceChildren();
      el.audienceGroup.classList.add('hidden');
    }

    const sizes = Array.isArray(group.sizes) ? group.sizes : [];
    const showSize = sizes.length >= 2;
    if (showSize) {
      renderChipGroup(
        el.sizeGroup,
        el.sizeStrip,
        [{ id: '', label: 'All' }, ...sizes.map((s) => ({ id: s, label: s }))],
        state.selectedSize,
        (id) => {
          state.selectedSize = id;
          renderSheet();
        }
      );
    } else {
      el.sizeStrip.replaceChildren();
      el.sizeGroup.classList.add('hidden');
    }

    const colors = Array.isArray(group.colors) ? group.colors : [];
    const showColor = colors.length >= 2;
    if (showColor) {
      renderChipGroup(
        el.colorGroup,
        el.colorStrip,
        [{ id: '', label: 'All' }, ...colors.map((c) => ({ id: c, label: c }))],
        state.selectedColor,
        (id) => {
          state.selectedColor = id;
          renderSheet();
        }
      );
    } else {
      el.colorStrip.replaceChildren();
      el.colorGroup.classList.add('hidden');
    }

    const packs = Array.isArray(group.packs) ? group.packs : [];
    const showPack = packs.length >= 2;
    if (showPack) {
      renderChipGroup(
        el.packGroup,
        el.packStrip,
        [{ id: '', label: 'All' }, ...packs.map((p) => ({ id: p, label: p }))],
        state.selectedPack,
        (id) => {
          state.selectedPack = id;
          renderSheet();
        }
      );
    } else {
      el.packStrip.replaceChildren();
      el.packGroup.classList.add('hidden');
    }

    if (showSort) {
      renderChipGroup(
        el.sortGroup,
        el.sortStrip,
        [
          { id: 'total', label: 'Total' },
          { id: 'unit', label: 'Per unit' },
        ],
        state.sortBy,
        (id) => {
          state.sortBy = id;
          renderSheet();
        }
      );
    } else {
      el.sortStrip.replaceChildren();
      el.sortGroup.classList.add('hidden');
    }

    el.filterBar.classList.toggle('hidden', !showAud && !showSize && !showColor && !showPack && !showSort);
  }

  function formatCacheFreshness(res) {
    if (!res?.cacheHit || !res?.cachedAt) return '';
    const ts = Date.parse(res.cachedAt);
    if (!Number.isFinite(ts)) return '';
    const mins = Math.max(0, Math.floor((Date.now() - ts) / 60000));
    if (mins < 1) return 'Cached just now';
    if (mins < 60) return `Cached ${mins}m ago`;
    const hrs = Math.floor(mins / 60);
    return `Cached ${hrs}h ago`;
  }

  function appendMetaSegment(node) {
    if (el.sheetMeta.childNodes.length > 0) {
      const sep = document.createElement('span');
      sep.className = 'meta-sep';
      sep.textContent = '·';
      el.sheetMeta.append(sep);
    }
    el.sheetMeta.append(node);
  }

  function renderSheetSummary(res, group, activeOffers) {
    el.sheetMeta.replaceChildren();
    const pool = activeOffers.length > 0 ? activeOffers : (group.offers || []);
    const inStockPool = pool.filter((o) => o.inStock !== false);
    const pricePool = inStockPool.length > 0 ? inStockPool : pool;
    const parts = [];

    if (pricePool.length > 0) {
      let minT = Infinity;
      let maxT = 0;
      const stores = new Set();
      pricePool.forEach((o) => {
        if (o.total < minT) minT = o.total;
        if (o.total > maxT) maxT = o.total;
        stores.add(String(o.storeName || '').toLowerCase());
      });
      parts.push(`${stores.size} RO ${stores.size === 1 ? 'store' : 'stores'}`);
      if (stores.size > 1 && maxT - minT >= 0.01) {
        parts.push(`${fmtNum(minT)}–${fmtNum(maxT)} RON`);
      } else {
        parts.push(`${fmtNum(minT)} RON`);
      }
    } else if (res.unpricedPdps?.length) {
      parts.push(`${res.unpricedPdps.length} RO ${res.unpricedPdps.length === 1 ? 'shop' : 'shops'} listed`);
    }

    if (parts.length > 0) {
      el.sheetMeta.append(document.createTextNode(parts.join(' · ')));
    }

    const cacheStr = formatCacheFreshness(res);
    if (cacheStr) {
      const cacheSpan = document.createElement('span');
      cacheSpan.className = 'meta-cache';
      cacheSpan.textContent = cacheStr;
      appendMetaSegment(cacheSpan);
    }

    const pm = res.priceMemory;
    const isPrimaryOrSingle = res.products?.length === 1 || group.isPrimary || group.id === res.products?.[0]?.id;
    if (pm && pm.seenCount >= 1 && isPrimaryOrSingle) {
      const currentMin = inStockPool.length > 0
        ? Math.min(...inStockPool.map((o) => o.total))
        : 0;

      let showedDelta = false;
      if (currentMin > 0 && pm.prevRon > 0) {
        const diff = currentMin - pm.prevRon;
        if (diff <= -0.5) {
          const deltaSpan = document.createElement('span');
          deltaSpan.className = 'meta-delta is-down';
          deltaSpan.textContent = `↓ ${fmtNum(Math.abs(diff))} RON vs last check`;
          appendMetaSegment(deltaSpan);
          showedDelta = true;
        } else if (diff >= 0.5) {
          const deltaSpan = document.createElement('span');
          deltaSpan.className = 'meta-delta is-up';
          deltaSpan.textContent = `↑ ${fmtNum(diff)} RON vs last check`;
          appendMetaSegment(deltaSpan);
          showedDelta = true;
        }
      }

      if (pm.lowestRon > 0 && (!showedDelta || pm.lowestRon < currentMin - 0.5)) {
        const lowSpan = document.createElement('span');
        lowSpan.className = 'meta-lowest';
        lowSpan.textContent = `Lowest seen: ${fmtNum(pm.lowestRon)} RON`;
        appendMetaSegment(lowSpan);
      }
    }

    if (state.euResult && Array.isArray(state.euResult.offers) && state.euResult.offers.length > 0) {
      const firstApprox = state.euResult.offers.find((o) => o.approxRon > 0);
      if (firstApprox) {
        const jump = document.createElement('button');
        jump.type = 'button';
        jump.className = 'hero-eu-jump';
        jump.textContent = `EU from ~${fmtNum(firstApprox.approxRon)} RON ↓`;
        jump.addEventListener('click', () => {
          el.euSection.scrollIntoView({ behavior: 'smooth', block: 'start' });
        });
        appendMetaSegment(jump);
      }
    }
  }

  function renderEUSection(roBestTotal) {
    el.euList.replaceChildren();
    el.euMarketStrip.replaceChildren();

    if (!state.euResult || !Array.isArray(state.euResult.offers) || state.euResult.offers.length === 0) {
      el.euSection.classList.add('hidden');
      el.euMoreBtn.classList.add('hidden');
      return;
    }

    el.euSection.classList.remove('hidden');
    el.euFxNote.textContent = state.euResult.fxNote || '';

    const allOffers = state.euResult.offers;
    const markets = Array.from(new Set(allOffers.map((o) => o.market).filter(Boolean)));
    if (markets.length >= 2) {
      el.euMarketStrip.classList.remove('hidden');
      const items = [{ id: '', label: `All (${allOffers.length})` }, ...markets.map((m) => ({ id: m, label: m }))];
      items.forEach((it) => {
        const b = document.createElement('button');
        b.type = 'button';
        b.className = `chip${state.selectedEUMarket === it.id ? ' is-active' : ''}`;
        b.textContent = it.label;
        b.addEventListener('click', () => {
          state.selectedEUMarket = it.id;
          state.euShowAll = false;
          renderEUSection(roBestTotal);
        });
        el.euMarketStrip.append(b);
      });
    } else {
      el.euMarketStrip.classList.add('hidden');
    }

    const filtered = state.selectedEUMarket
      ? allOffers.filter((o) => o.market === state.selectedEUMarket)
      : allOffers;
    const visible = state.euShowAll ? filtered : filtered.slice(0, EU_PREVIEW_LIMIT);

    visible.forEach((eu) => {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'eu-row';
      btn.title = eu.title || '';

      const badge = document.createElement('span');
      badge.className = 'eu-badge';
      badge.textContent = eu.market;

      const merchant = document.createElement('div');
      merchant.className = 'row-merchant';

      const prim = document.createElement('div');
      prim.className = 'row-primary';
      const store = document.createElement('span');
      store.className = 'store-name';
      store.textContent = eu.storeName;
      prim.append(store);

      if (eu.linkType && eu.linkType !== 'store') {
        const cue = document.createElement('span');
        cue.className = 'cue-tag';
        cue.textContent = eu.linkType === 'google' ? 'Google ↗' : 'Search ↗';
        prim.append(cue);
      } else {
        const cue = document.createElement('span');
        cue.className = 'cue-arrow';
        cue.textContent = '↗';
        prim.append(cue);
      }

      const sub = document.createElement('span');
      sub.className = 'row-sub';
      sub.textContent = eu.title;
      merchant.append(prim, sub);

      const shipsHint = typeof eu.shipsToRoHint === 'string' ? eu.shipsToRoHint.trim() : '';
      const shipsToRo = shipsHint.startsWith('Ships to RO');
      if (shipsHint) {
        const hintEl = document.createElement('span');
        hintEl.className = `eu-ship-hint${shipsToRo ? ' is-ships' : ''}`;
        hintEl.textContent = shipsHint;
        merchant.append(hintEl);
      }

      const deltaCell = document.createElement('div');
      deltaCell.className = 'eu-delta-cell';
      if (roBestTotal !== null && eu.approxRon > 0) {
        const diff = eu.approxRon - roBestTotal;
        if (Math.abs(diff) < 1) {
          const same = document.createElement('span');
          same.className = 'row-delta';
          same.textContent = 'Same as RO';
          deltaCell.append(same);
        } else if (diff < 0) {
          if (shipsToRo) {
            const pill = document.createElement('span');
            pill.className = 'eu-cheaper-pill';
            pill.textContent = `−${fmtNum(Math.abs(diff))} RON vs RO`;
            deltaCell.append(pill);
          } else {
            const mutedSave = document.createElement('span');
            mutedSave.className = 'row-delta is-muted';
            mutedSave.textContent = `−${fmtNum(Math.abs(diff))} RON vs RO`;
            deltaCell.append(mutedSave);
          }
        } else {
          const plus = document.createElement('span');
          plus.className = 'row-delta';
          plus.textContent = `+${fmtNum(diff)} RON`;
          deltaCell.append(plus);
        }
      } else {
        const dash = document.createElement('span');
        dash.className = 'row-delta is-muted';
        dash.textContent = '—';
        deltaCell.append(dash);
      }

      const right = document.createElement('div');
      right.className = 'row-price';
      const tot = document.createElement('span');
      tot.className = 'total-val';
      tot.textContent = eu.approxRon > 0 ? `~${fmtNum(eu.approxRon)} RON` : eu.localPriceFormatted;
      const loc = document.createElement('span');
      loc.className = 'breakdown';
      loc.textContent = eu.localPriceFormatted;
      right.append(tot, loc);

      btn.append(badge, merchant, deltaCell, right);
      btn.addEventListener('click', () => openExternal(eu.url));
      el.euList.append(btn);
    });

    if (filtered.length > EU_PREVIEW_LIMIT) {
      el.euMoreBtn.classList.remove('hidden');
      el.euMoreBtn.textContent = state.euShowAll
        ? 'Show fewer EU offers'
        : `Show all ${filtered.length} EU offers`;
    } else {
      el.euMoreBtn.classList.add('hidden');
    }
  }

  function renderSheet() {
    const res = state.result;
    const group = state.activeProduct;
    if (!res || !group) return;

    renderCorrectionBanner(el.sheetCorrection, res);
    el.sheetTitle.textContent = group.displayName;

    const heroCandidates = [group.imageUrl, ...(group.offers || []).map((o) => o.imageUrl)];
    const validHeroUrls = uniqueValidUrls(heroCandidates);
    const hasHeroThumb = validHeroUrls.length > 0;
    el.sheetHero.classList.toggle('no-thumb', !hasHeroThumb);
    el.heroPad.classList.toggle('hidden', !hasHeroThumb);
    if (hasHeroThumb) {
      populateThumbPad(el.heroPad, validHeroUrls, group.displayName, true);
    }

    const filtered = (group.offers || []).filter((o) => {
      if (state.selectedAudience && o.audience && o.audience !== state.selectedAudience) {
        return false;
      }
      if (state.selectedColor && String(o.color || '').toLowerCase() !== state.selectedColor.toLowerCase()) {
        return false;
      }
      if (state.selectedPack && String(o.packLabel || '').toLowerCase() !== state.selectedPack.toLowerCase()) {
        return false;
      }
      return true;
    });

    const mainOffersRaw = [];
    const unsizedOffers = [];
    filtered.forEach((o) => {
      if (!state.selectedSize) {
        mainOffersRaw.push(o);
      } else if (Array.isArray(o.sizes) && o.sizes.length > 0) {
        if (o.sizes.includes(state.selectedSize)) mainOffersRaw.push(o);
      } else {
        unsizedOffers.push(o);
      }
    });

    const unitPriceCount = mainOffersRaw.filter((o) => Number(o.unitPriceVal) > 0).length;
    const showSort = Boolean(group.hasUnitPrices) && unitPriceCount >= 2;
    if (!showSort) {
      state.sortBy = 'total';
    }

    renderStrips(group, showSort);

    const mainOffers = [...mainOffersRaw];
    if (showSort && state.sortBy === 'unit') {
      mainOffers.sort((a, b) => {
        const aOOS = a.inStock === false;
        const bOOS = b.inStock === false;
        if (aOOS !== bOOS) return aOOS ? 1 : -1;
        const aHas = Number(a.unitPriceVal) > 0;
        const bHas = Number(b.unitPriceVal) > 0;
        if (aHas !== bHas) return aHas ? -1 : 1;
        if (aHas && bHas && Math.abs(a.unitPriceVal - b.unitPriceVal) > 0.005) {
          return a.unitPriceVal - b.unitPriceVal;
        }
        if (Math.abs(a.total - b.total) > 0.005) {
          return a.total - b.total;
        }
        if (Boolean(a.shippingKnown) !== Boolean(b.shippingKnown)) {
          return a.shippingKnown ? -1 : 1;
        }
        return String(a.storeName || '').localeCompare(String(b.storeName || ''));
      });
    }

    const hasGroupThumbs = (group.offers || []).some((o) => isValidImgUrl(o.imageUrl));
    el.offerList.classList.toggle('no-thumbs', !hasGroupThumbs);
    el.unsizedList.classList.toggle('no-thumbs', !hasGroupThumbs);
    el.outliersList.classList.toggle('no-thumbs', !hasGroupThumbs);

    // Find cheapest in-stock verified offer by total landed cost.
    let bestVerifiedIdx = -1;
    let bestKnownTotal = null;
    mainOffers.forEach((o, idx) => {
      if (o.shippingKnown === true && o.inStock !== false) {
        if (bestKnownTotal === null || o.total < bestKnownTotal - 0.005) {
          bestKnownTotal = o.total;
          bestVerifiedIdx = idx;
        }
      }
    });

    renderSheetSummary(res, group, mainOffers);

    el.spotlightSlot.replaceChildren();
    el.offerList.replaceChildren();

    if (mainOffers.length === 0) {
      el.spotlightSlot.classList.add('hidden');
      el.offerList.classList.add('hidden');
      el.offerEmpty.classList.remove('hidden');
      el.offerEmpty.textContent = state.selectedSize
        ? `No exact EU ${state.selectedSize} match listed in titles.`
        : 'No priced offers in this selection.';
    } else {
      el.offerEmpty.classList.add('hidden');
      const isUnitSort = showSort && state.sortBy === 'unit';
      const showSpotlight = !isUnitSort && mainOffers[0].shippingKnown === true && mainOffers[0].inStock !== false;

      if (showSpotlight) {
        el.spotlightSlot.classList.remove('hidden');
        el.spotlightSlot.append(
          makeSpotlightCard(mainOffers[0], {
            showSelectedSize: state.selectedSize,
            showThumb: hasGroupThumbs,
          })
        );

        const remaining = mainOffers.slice(1);
        if (remaining.length > 0) {
          el.offerList.classList.remove('hidden');
          remaining.forEach((o, stackIdx) => {
            el.offerList.append(
              makeOfferRow(o, {
                showSelectedSize: state.selectedSize,
                bestKnownTotal,
                showThumb: hasGroupThumbs,
                index: stackIdx,
                isBestVerified: false,
                isUnitSort: false,
              })
            );
          });
        } else {
          el.offerList.classList.add('hidden');
        }
      } else {
        el.spotlightSlot.classList.add('hidden');
        el.offerList.classList.remove('hidden');
        mainOffers.forEach((o, stackIdx) => {
          el.offerList.append(
            makeOfferRow(o, {
              showSelectedSize: state.selectedSize,
              bestKnownTotal,
              showThumb: hasGroupThumbs,
              index: stackIdx,
              isBestVerified: !isUnitSort && stackIdx === bestVerifiedIdx,
              isUnitSort,
            })
          );
        });
      }
    }

    el.unsizedList.replaceChildren();
    if (unsizedOffers.length > 0) {
      el.unsizedSection.classList.remove('hidden');
      el.unsizedSummary.textContent = `Size not listed in title (${unsizedOffers.length}) — check on site`;
      if (!state.unsizedTouched) {
        el.unsizedSection.open = mainOffers.length === 0;
      }
      unsizedOffers.forEach((o, idx) => {
        el.unsizedList.append(
          makeOfferRow(o, {
            showSelectedSize: '',
            bestKnownTotal,
            showThumb: hasGroupThumbs,
            index: idx,
            isBestVerified: false,
          })
        );
      });
    } else {
      el.unsizedSection.classList.add('hidden');
    }

    el.unpricedList.replaceChildren();
    if (Array.isArray(res.unpricedPdps) && res.unpricedPdps.length > 0) {
      el.unpricedSection.classList.remove('hidden');
      el.unpricedSummary.textContent = `Also listed in Romania — price on site (${res.unpricedPdps.length})`;
      if (!state.unpricedTouched) {
        el.unpricedSection.open = (group.offers || []).length === 0;
      }
      res.unpricedPdps.forEach((u) => {
        const btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'unpriced-link';
        btn.title = u.title;

        const main = document.createElement('span');
        main.className = 'unpriced-main';
        const store = document.createElement('span');
        store.className = 'unpriced-store';
        store.textContent = u.storeName;
        const title = document.createElement('span');
        title.className = 'unpriced-title';
        title.textContent = u.title;
        main.append(store, title);

        const arr = document.createElement('span');
        arr.className = 'unpriced-arrow';
        arr.textContent = '↗';

        btn.append(main, arr);
        btn.addEventListener('click', () => openExternal(u.url));
        el.unpricedList.append(btn);
      });
    } else {
      el.unpricedSection.classList.add('hidden');
    }

    el.outliersList.replaceChildren();
    const outliers = Array.isArray(group.outliers) ? group.outliers : [];
    if (outliers.length > 0) {
      el.outliersSection.classList.remove('hidden');
      el.outliersSummary.textContent = `Filtered outliers (${outliers.length})`;
      if (!state.outliersTouched) {
        el.outliersSection.open = false;
      }
      outliers.forEach((o, idx) => {
        el.outliersList.append(
          makeOfferRow(o, {
            showSelectedSize: '',
            bestKnownTotal: null,
            showThumb: hasGroupThumbs,
            index: idx,
            isBestVerified: false,
          })
        );
      });
    } else {
      el.outliersSection.classList.add('hidden');
    }

    const inStockMain = mainOffers.filter((o) => o.inStock !== false);
    const inStockAll = (group.offers || []).filter((o) => o.inStock !== false);
    const roBestForEU = bestKnownTotal !== null
      ? bestKnownTotal
      : (inStockMain.length > 0 ? inStockMain[0].total : (inStockAll.length > 0 ? inStockAll[0].total : null));
    state.roBestForEU = roBestForEU;
    renderEUSection(roBestForEU);

    if (res.hiddenCount > 0) {
      el.noiseNote.textContent = `${res.hiddenCount} unrelated results hidden`;
      el.sheetFooter.classList.remove('hidden');
    } else {
      el.sheetFooter.classList.add('hidden');
    }
  }

  async function runSearch(query, forceRefresh = false) {
    const q = String(query || '').trim();
    if (q.length < 2) {
      el.launchError.textContent = 'Enter at least 2 characters.';
      el.launchError.classList.remove('hidden');
      return;
    }

    closeAllSuggests();
    const reqSeq = ++state.searchSeq;
    state.euSeq += 1;
    el.checkEuBtn.textContent = 'Check EU';
    el.checkEuBtn.disabled = false;

    el.launchError.classList.add('hidden');
    el.searchInput.value = q;
    syncClearBtn();
    el.topbarSearchInput.value = q;
    el.statusText.textContent = forceRefresh ? `Refreshing "${q}"...` : `Searching "${q}"...`;
    state.euResult = null;
    state.selectedEUMarket = '';
    state.euShowAll = false;
    showView('status');

    try {
      const res = await app().Search(q, forceRefresh);
      if (reqSeq !== state.searchSeq) return;

      state.result = res;

      if (!res.products || res.products.length === 0) {
        if (res.unpricedPdps && res.unpricedPdps.length > 0) {
          saveRecent(res.correctedQuery || q);
          selectProductGroup({
            id: 'unpriced-only',
            displayName: res.correctedQuery || q,
            storeCount: 0,
            offers: [],
            audiences: [],
            sizes: [],
          });
          return;
        }
        showView('launch');
        const filteredSuffix = res.hiddenCount > 0 ? ` (${res.hiddenCount} unrelated filtered)` : '';
        el.launchError.textContent = `No matching offers found for "${q}"${filteredSuffix}.`;
        el.launchError.classList.remove('hidden');
        el.searchInput.focus();
        return;
      }

      saveRecent(res.correctedQuery || q);

      if (res.products.length === 1) {
        selectProductGroup(res.products[0]);
      } else {
        renderPicker();
        showView('picker');
        window.scrollTo(0, 0);
      }
    } catch (err) {
      if (reqSeq !== state.searchSeq) return;
      showView('launch');
      el.launchError.textContent = err?.message || String(err);
      el.launchError.classList.remove('hidden');
    }
  }

  async function runCheckEU() {
    if (!state.result) return;
    const euQuery = (state.activeProduct?.id !== 'unpriced-only' && state.activeProduct?.displayName)
      || state.result?.correctedQuery
      || state.result?.query;
    if (!euQuery) return;

    const reqSeq = ++state.euSeq;
    const searchSeqAtStart = state.searchSeq;

    el.checkEuBtn.textContent = 'Checking EU...';
    el.checkEuBtn.disabled = true;
    try {
      const euRes = await app().CheckEU(euQuery, false);
      if (reqSeq !== state.euSeq || searchSeqAtStart !== state.searchSeq) return;

      state.euResult = euRes;
      state.selectedEUMarket = '';
      state.euShowAll = false;
      renderSheet();
    } catch (err) {
      if (reqSeq !== state.euSeq || searchSeqAtStart !== state.searchSeq) return;
      el.euSection.classList.remove('hidden');
      el.euFxNote.textContent = err?.message || String(err);
    } finally {
      if (reqSeq === state.euSeq) {
        el.checkEuBtn.textContent = 'Check EU';
        el.checkEuBtn.disabled = false;
      }
    }
  }

  function openKeyDialog() {
    el.keyError.classList.add('hidden');
    el.keyInput.value = state.serperKey || '';
    el.keyStatus.classList.toggle('hidden', !(state.serperKey || state.hasEnvOrSavedKey));
    el.keyDialog.showModal();
    el.keyInput.focus();
  }

  el.keyForm.addEventListener('submit', async (e) => {
    e.preventDefault();
    el.keyError.classList.add('hidden');
    const keyVal = el.keyInput.value.trim();

    try {
      await app().SavePrefs({
        serperKey: keyVal,
        delivery: 'courier',
        payment: 'card',
        emagGenius: 'none',
        farmaciaTeiElite: false,
        sephoraGold: false,
        unknownShipEstimate: 0,
      });
      state.serperKey = keyVal;
      const hasAnyKey = keyVal ? true : await app().HasSerperKey();
      updateKeyIndicators(hasAnyKey);
      if (hasAnyKey) el.launchError.classList.add('hidden');
      el.keyDialog.close();
    } catch (err) {
      el.keyError.textContent = err?.message || 'Could not save API key.';
      el.keyError.classList.remove('hidden');
    }
  });

  el.unsizedSection.addEventListener('toggle', () => {
    if (state.view === 'sheet') state.unsizedTouched = true;
  });

  el.unpricedSection.addEventListener('toggle', () => {
    if (state.view === 'sheet') state.unpricedTouched = true;
  });

  el.outliersSection.addEventListener('toggle', () => {
    if (state.view === 'sheet') state.outliersTouched = true;
  });

  el.euMoreBtn.addEventListener('click', () => {
    state.euShowAll = !state.euShowAll;
    renderEUSection(state.roBestForEU);
  });

  el.searchInput.addEventListener('input', syncClearBtn);

  el.searchClear.addEventListener('click', () => {
    closeAllSuggests();
    el.searchInput.value = '';
    syncClearBtn();
    el.launchError.classList.add('hidden');
    el.searchInput.focus();
  });

  el.searchForm.addEventListener('submit', (e) => {
    e.preventDefault();
    runSearch(el.searchInput.value, false);
  });

  el.topbarSearchForm.addEventListener('submit', (e) => {
    e.preventDefault();
    runSearch(el.topbarSearchInput.value, false);
  });

  el.backBtn.addEventListener('click', () => {
    if (state.view === 'sheet' && state.result && state.result.products.length > 1) {
      renderPicker();
      showView('picker');
      window.scrollTo(0, 0);
    } else {
      showView('launch');
      el.searchInput.focus();
      el.searchInput.select();
    }
  });

  el.pickerRefreshBtn.addEventListener('click', () => {
    if (state.result) runSearch(state.result.query, true);
  });

  el.sheetRefreshBtn.addEventListener('click', () => {
    if (state.result) runSearch(state.result.query, true);
  });

  el.checkEuBtn.addEventListener('click', runCheckEU);
  el.keyBtn.addEventListener('click', openKeyDialog);
  el.hintKeyBtn.addEventListener('click', openKeyDialog);
  el.keyCloseBtn.addEventListener('click', () => el.keyDialog.close());
  el.keyCancelBtn.addEventListener('click', () => el.keyDialog.close());

  document.addEventListener('keydown', (e) => {
    const active = document.activeElement;
    const inInput = active && (active.tagName === 'INPUT' || active.tagName === 'TEXTAREA');
    if ((e.ctrlKey && e.key.toLowerCase() === 'k') || (e.key === '/' && !inInput && !el.keyDialog.open)) {
      e.preventDefault();
      if (state.view === 'launch') {
        el.searchInput.focus();
        el.searchInput.select();
      } else {
        el.topbarSearchInput.focus();
        el.topbarSearchInput.select();
      }
    } else if (e.key === 'Escape' && !el.keyDialog.open && state.view !== 'launch') {
      el.backBtn.click();
    }
  });

  attachAutocomplete(el.searchInput, el.searchForm, el.searchSuggest);
  attachAutocomplete(el.topbarSearchInput, el.topbarSearchForm, el.topbarSuggest);

  async function boot() {
    renderRecent();
    showView('launch');
    try {
      const [prefs, hasKey] = await Promise.all([app().GetPrefs(), app().HasSerperKey()]);
      if (prefs?.serperKey) state.serperKey = prefs.serperKey;
      updateKeyIndicators(Boolean(hasKey));
    } catch {
      updateKeyIndicators(true);
    }
    syncClearBtn();
    el.searchInput.focus();
  }

  boot();
})();
