import { element } from './text.mjs';

const presets = [
  ['LM Studio', 'lm-studio-local', 'http://127.0.0.1:1234/v1'],
  ['llama.cpp', 'llamacpp-local', 'http://127.0.0.1:8080/v1'],
  ['vLLM', 'vllm-local', 'http://127.0.0.1:8000/v1'],
  ['Ollama', 'ollama-local', 'http://127.0.0.1:11434/v1'],
  ['MLX LM', 'mlx-lm-local', 'http://127.0.0.1:8080/v1', false],
  ['SGLang', 'sglang-local', 'http://127.0.0.1:30000/v1'],
  ['LocalAI', 'localai-local', 'http://127.0.0.1:8080/v1', false],
  ['OpenVINO Model Server', 'openvino-local', 'http://127.0.0.1:8000/v3', false],
  ['Custom server', 'custom-local', ''],
];

export function localEndpointView(request) {
  const section = element('details', undefined, 'model-detail-row');
  const form = element('form');
  const preset = element('select'), id = element('input'), endpoint = element('input');
  const structured = element('input'), selfHosted = element('input');
  structured.type = 'checkbox';
  selfHosted.type = 'checkbox';
  endpoint.type = 'url';
  endpoint.placeholder = 'http://127.0.0.1:8080/v1';
  endpoint.required = true;
  id.maxLength = 64;
  id.pattern = '[a-z][a-z0-9\\-]{0,63}';
  id.required = true;
  const submit = element('button', 'Discover models', 'quiet');
  const preview = element('div');
  preview.setAttribute('aria-live', 'polite');
  for (const [index, [name]] of presets.entries()) {
    const option = element('option', name);
    option.value = String(index);
    preset.append(option);
  }
  const setPreset = () => {
    const [, slug, url, schema] = presets[Number(preset.value)] || presets[0];
    id.value = slug;
    endpoint.value = url;
    structured.checked = schema ?? url !== '';
    preview.replaceChildren();
  };
  setPreset();
  preset.addEventListener('change', setPreset);
  structured.addEventListener('change', () => preview.replaceChildren());
  selfHosted.addEventListener('change', () => preview.replaceChildren());
  for (const control of [id, endpoint]) control.addEventListener('input', () => preview.replaceChildren());
  for (const [name, control] of [['Server', preset], ['Provider ID', id], ['Local address', endpoint]]) {
    const label = element('label', name);
    label.append(control);
    form.append(label);
  }
  const formatLabel = element('label');
  formatLabel.append(structured, document.createTextNode(' Use server JSON schema support'));
  const networkLabel = element('label');
  networkLabel.append(selfHosted, document.createTextNode(' This private-network server is mine'));
  form.append(formatLabel, networkLabel, submit, preview);
  section.append(element('summary', 'Connect a local server'), element('p', 'Start the server with a model loaded. Discovery reads its model list.', 'hint'), form);
  form.addEventListener('submit', async event => {
    event.preventDefault();
    const provider = id.value, address = endpoint.value, structuredOutput = structured.checked, ownServer = selfHosted.checked;
    submit.disabled = true;
    preview.replaceChildren();
    try {
      const { review } = await request({action: 'endpoint_review', provider, endpoint: address, structuredOutput, selfHosted: ownServer});
      if (id.value !== provider || endpoint.value !== address || structured.checked !== structuredOutput || selfHosted.checked !== ownServer) return;
      if (!review?.id || !review.models?.length) throw Error('The review did not include any models.');
      const list = element('ul');
      for (const name of review.models) list.append(element('li', name));
      const save = element('button', 'Import models', 'primary');
      save.type = 'button';
      save.addEventListener('click', async () => {
        save.disabled = true;
        try {
          const { confirmed } = await request({action: 'endpoint_save', reviewId: review.id});
          if (!confirmed) throw Error('The local models were not imported.');
          preview.replaceChildren(element('p', 'Models imported. Choose one in the composer or assign it to a specialist.'));
        } catch (error) {
          preview.replaceChildren(element('p', error.message, 'issue'));
        }
      });
      preview.append(element('p', review.destination, 'hint'), list);
      if (ownServer) preview.append(element('p', 'Model requests will be sent to this server on your private network.', 'hint'));
      if (review.options?.native_structured === 'true') preview.append(element('p', 'Use the server’s JSON schema support for structured requests.', 'hint'));
      preview.append(element('p', 'Tool calling and other capabilities depend on the loaded model and server.', 'hint'), save);
    } catch (error) {
      preview.append(element('p', error.message, 'issue'));
    } finally {
      submit.disabled = false;
    }
  });
  return section;
}
