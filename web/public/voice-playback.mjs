import { voiceText } from './voice-reply.mjs';

export function voicePlayback(environment = globalThis) {
  let speaking, speechGeneration = 0;
  function stopSpeaking() {
    speechGeneration++;
    speaking?.();
    environment.speechSynthesis?.cancel();
  }
  async function speak(text) {
    const synth = environment.speechSynthesis;
    if (!synth) throw new Error('Speech playback is unavailable. Your reply is in the chat.');
    const version = speechGeneration;
    if (!synth.getVoices().length) await new Promise(resolve => {
      const finish = () => {
        clearTimeout(timer);
        synth.removeEventListener('voiceschanged', finish);
        resolve();
      };
      const timer = setTimeout(finish, 1000);
      synth.addEventListener('voiceschanged', finish);
    });
    if (version !== speechGeneration) return;
    const voices = synth.getVoices().filter(voice => voice.localService);
    if (!voices.length) throw new Error('Install a local system voice to hear replies. Your reply is in the chat.');
    const voice = voices.find(voice => voice.lang.startsWith(environment.navigator.language?.split('-')[0] || 'en')) || voices[0];
    const plain = voiceText(text);
    for (const chunk of plain.match(/[^.!?\n]{1,500}[.!?\n]?/g) || []) {
      if (version !== speechGeneration) return;
      await new Promise((resolve, reject) => {
        const utterance = new environment.SpeechSynthesisUtterance(chunk);
        const finish = error => {
          if (speaking !== finish) return;
          speaking = undefined;
          if (error) reject(error);
          else resolve();
        };
        utterance.voice = voice;
        utterance.onend = () => finish();
        utterance.onerror = event => finish(new Error('Speech playback stopped: ' + event.error));
        speaking = finish;
        synth.speak(utterance);
      });
    }
  }
  return { speak, stopSpeaking };
}
