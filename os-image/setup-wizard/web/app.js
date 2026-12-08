(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);
  let state = { mode: 'lan', vpnProfile: '', adminProfile: '' };

  function showError(el, msg) {
    if (!msg) {
      el.textContent = '';
      el.classList.add('hidden');
      return;
    }
    el.textContent = msg;
    el.classList.remove('hidden');
  }

  function downloadText(filename, content) {
    const blob = new Blob([content], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  function syncEndpointMode() {
    const mode = document.querySelector('input[name="endpointMode"]:checked')?.value || 'duckdns';
    $('duckdnsFields').classList.toggle('hidden', mode !== 'duckdns');
    $('customEndpointField').classList.toggle('hidden', mode !== 'custom');
  }

  function syncWifiInput() {
    const manual = $('wifiManualToggle').checked;
    $('wifiManualWrap').classList.toggle('hidden', !manual);
    $('wifiSelect').disabled = manual;
  }

  function populateWifiList(networks) {
    const sel = $('wifiSelect');
    sel.innerHTML = '';
    if (!Array.isArray(networks) || networks.length === 0) {
      const opt = document.createElement('option');
      opt.value = '';
      opt.textContent = 'Nenhuma rede encontrada — digite manualmente';
      sel.appendChild(opt);
      $('wifiManualToggle').checked = true;
      syncWifiInput();
      return;
    }

    const placeholder = document.createElement('option');
    placeholder.value = '';
    placeholder.textContent = 'Selecione uma rede Wi-Fi...';
    sel.appendChild(placeholder);

    for (const net of networks) {
      if (!net || !net.ssid) continue;
      const opt = document.createElement('option');
      opt.value = net.ssid;
      const sec = net.security ? net.security : 'Aberta';
      const sig = typeof net.signal === 'number' ? ` (${net.signal}%)` : '';
      opt.textContent = `${net.ssid}${sig} — ${sec}`;
      sel.appendChild(opt);
    }
  }

  async function loadStatus() {
    try {
      const res = await fetch('/api/status', { cache: 'no-store' });
      if (!res.ok) throw new Error('Falha ao consultar estado inicial.');
      const data = await res.json();
      state.mode = data.mode || 'lan';

      if (state.mode === 'hotspot') {
        $('modeBadge').textContent = `Modo Hotspot · ${data.hotspot_ssid || 'TorGate-Setup'}`;
        $('wifiSection').classList.remove('hidden');
        populateWifiList(data.wifi_networks || []);
      } else {
        $('modeBadge').textContent = `Modo LAN · ${data.hostname || 'torgate'}.local`;
        $('wifiSection').classList.add('hidden');
      }

      if (data.default_wg_port) $('wgPort').value = data.default_wg_port;
      if (data.default_admin_port) $('adminPort').value = data.default_admin_port;

      if (data.provisioned) {
        $('submitBtn').disabled = true;
        showError($('formError'), 'Este dispositivo já foi provisionado. Conclua ou reinicie o sistema.');
      }
    } catch (err) {
      $('modeBadge').textContent = 'Erro de comunicação';
      showError($('formError'), err.message || 'Erro ao carregar status do dispositivo.');
    }
  }

  async function onSubmit(ev) {
    ev.preventDefault();
    const errBox = $('formError');
    showError(errBox, '');

    const endpointMode = document.querySelector('input[name="endpointMode"]:checked')?.value || 'duckdns';
    const password = $('adminPassword').value;
    const confirm = $('adminPasswordConfirm').value;

    if (password.length < 12) {
      showError(errBox, 'A senha administrativa deve ter pelo menos 12 caracteres.');
      return;
    }
    if (password !== confirm) {
      showError(errBox, 'A confirmação da senha administrativa não confere.');
      return;
    }

    const payload = {
      endpoint_mode: endpointMode,
      duckdns_domain: $('duckdnsDomain').value.trim(),
      duckdns_token: $('duckdnsToken').value.trim(),
      custom_endpoint: $('customEndpoint').value.trim(),
      wg_port: Number($('wgPort').value),
      admin_port: Number($('adminPort').value),
      admin_password: password,
      admin_password_confirm: confirm,
      wifi_ssid: '',
      wifi_password: '',
      wifi_country: $('wifiCountry').value.trim().toUpperCase() || 'BR'
    };

    if (state.mode === 'hotspot') {
      payload.wifi_ssid = $('wifiManualToggle').checked
        ? $('wifiSsid').value.trim()
        : $('wifiSelect').value.trim();
      payload.wifi_password = $('wifiPassword').value;
      if (!payload.wifi_ssid) {
        showError(errBox, 'Selecione ou digite o nome (SSID) da rede Wi-Fi doméstica.');
        return;
      }
    }

    const btn = $('submitBtn');
    btn.disabled = true;
    btn.textContent = 'Gerando chaves e configurando...';

    try {
      const res = await fetch('/api/setup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        throw new Error(data.error || `Falha no provisionamento (HTTP ${res.status}).`);
      }

      state.vpnProfile = data.vpn_profile || '';
      state.adminProfile = data.admin_profile || '';

      $('vpnQr').src = `data:image/png;base64,${data.vpn_qr_png_b64}`;
      $('adminQr').src = `data:image/png;base64,${data.admin_qr_png_b64}`;
      $('tlsFingerprint').textContent = data.tls_fingerprint_sha256 || '—';
      $('dashboardUrl').textContent = data.dashboard_url || 'https://10.88.0.1:8443';
      $('portsSummary').textContent = `UDP ${data.wg_port} e UDP ${data.admin_port}`;

      $('setupView').classList.add('hidden');
      $('resultView').classList.remove('hidden');
      window.scrollTo({ top: 0, behavior: 'auto' });
    } catch (err) {
      showError(errBox, err.message || 'Erro ao aplicar configurações.');
      btn.disabled = false;
      btn.textContent = 'Gerar Chaves e Provisionar TorGate';
    }
  }

  async function onFinish() {
    const errBox = $('finishError');
    const btn = $('finishBtn');
    showError(errBox, '');
    btn.disabled = true;
    btn.textContent = 'Ativando serviços...';

    try {
      const res = await fetch('/api/finish', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: '{}'
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        throw new Error(data.error || 'Falha ao acionar ativação.');
      }
      $('finishDone').classList.remove('hidden');
      btn.textContent = 'Ativação iniciada';
    } catch (err) {
      showError(errBox, err.message || 'Erro ao concluir.');
      btn.disabled = false;
      btn.textContent = 'Concluir e Ativar TorGate';
    }
  }

  document.querySelectorAll('input[name="endpointMode"]').forEach((el) => {
    el.addEventListener('change', syncEndpointMode);
  });
  $('wifiManualToggle').addEventListener('change', syncWifiInput);
  $('setupForm').addEventListener('submit', onSubmit);
  $('downloadVpnBtn').addEventListener('click', () => downloadText('tor-vpn.conf', state.vpnProfile));
  $('downloadAdminBtn').addEventListener('click', () => downloadText('tor-admin.conf', state.adminProfile));
  $('finishBtn').addEventListener('click', onFinish);

  syncEndpointMode();
  loadStatus();
})();
