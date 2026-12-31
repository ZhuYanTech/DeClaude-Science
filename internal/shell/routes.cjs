// Register only the fixed, local desktop endpoints. Preserve the workspace
// session, same-origin and CSRF checks on every preferences request.
module.exports.mount = function mount(server, preHandler) {
  for (const [name, endpoint] of [['models', 'settings'], ['updates', 'updates'], ['language', 'language']]) {
    server.post('/api/preferences/declaude-' + name, {preHandler, bodyLimit: 32768}, async (req, reply) => {
      reply.header('Cache-Control', 'no-store');
      if (req.headers.origin !== 'http://' + req.headers.host ||
          !/^application\/json(?:;|$)/i.test(req.headers['content-type'] || '')) {
        return reply.code(403).send({detail: 'Open preferences from workspace settings.'});
      }
      try {
        const response = await module.exports.post(endpoint, req.body, AbortSignal.timeout(25000));
        const data = await response.json();
        if (endpoint === 'language' && response.ok) module.exports.useLanguage(data);
        return reply.code(response.status).send(data);
      } catch {
        return reply.code(503).send({detail: 'Reopen DeClaude Science to reconnect to settings.'});
      }
    });
  }
};
