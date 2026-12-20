'use strict';
'require view';
'require rpc';

// LuCI's Services › Linker: asks the router (rpcd, luci.linker) for a
// one-time sign-in link and opens Linker's web page with it, on the host
// this LuCI page was opened with and the port from /etc/config/linker.
// When LuCI was opened on an address the page is not served on (the WAN,
// a VPN), it opens the page on one it is served on (the LAN's) instead.
// Linker serves plain HTTP, so the link is http:// even under HTTPS LuCI.

var callLoginLink = rpc.declare({
	object: 'luci.linker',
	method: 'login_link'
});

// linkerHost: LuCI's own host, unless that is an address the page is not
// served on (res.hosts lists those it is; none: any address). A name is
// kept: it may well resolve to one of them.
function linkerHost(res) {
	var host = window.location.hostname;
	var bare = host.replace(/^\[|\]$/g, '').toLowerCase();
	var hosts = (res && Array.isArray(res.hosts)) ? res.hosts : [];
	var literal = /^[0-9.]+$/.test(bare) || bare.indexOf(':') >= 0;
	if (!hosts.length || !literal || hosts.indexOf(bare) >= 0)
		return host;
	return hosts[0].indexOf(':') >= 0 ? '[' + hosts[0] + ']' : hosts[0];
}

function linkerURL(res) {
	return 'http://' + linkerHost(res) + ':' + res.port + '/login#code=' + res.code;
}

// openLinker: a fresh link each time (a code works once).
function openLinker() {
	return callLoginLink().then(function(res) {
		if (res && res.code)
			window.location.replace(linkerURL(res));
	});
}

return view.extend({
	load: function() {
		return callLoginLink().catch(function(err) {
			return { error: 'rpc', message: String(err) };
		});
	},

	render: function(res) {
		var title = E('h2', {}, [ 'Linker' ]);
		if (!res || !res.code) {
			var msg = (res && res.message) || _('Linker did not answer.');
			return E('div', { 'class': 'cbi-map' }, [
				title,
				E('div', { 'class': 'alert-message warning' }, [ msg ]),
				E('p', {}, [ _('Over SSH: /etc/init.d/linker start, or see logread -e linker.') ])
			]);
		}
		var url = linkerURL(res);
		// Replace this page in the history, so Back returns to LuCI's
		// previous page rather than here (which would open Linker again).
		window.setTimeout(function() { window.location.replace(url); }, 0);
		return E('div', { 'class': 'cbi-map' }, [
			title,
			E('p', {}, [ _('Opening Linker…') ]),
			E('p', {}, [
				E('button', { 'class': 'btn cbi-button cbi-button-action', 'click': openLinker }, [ _('Open Linker') ])
			])
		]);
	},

	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
