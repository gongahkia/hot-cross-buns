import { fixture } from '../web/tests/fixture.mjs';
import { journeyPrompts, workJourneyFixture } from '../web/tests/work-journey-fixture.mjs';

// isolated state and a scripted local provider: no personal data or paid inference.
const approval = process.argv.includes('--approval');
const journeys = process.argv.includes('--journeys');
const app = journeys ? await workJourneyFixture() : await fixture({inlineWork:true, chatCount:1, introductionStatus:'skipped', providerFaults:approval?[]:[503,503]});
const prompts = Object.fromEntries(Object.entries(journeyPrompts).filter(([name]) => name !== 'dispatch'));
console.log(JSON.stringify({url:app.url,scenario:journeys?prompts:approval?'Send: Run fixture approval. Review site access.':'Send: Run fixture activity. Read the note and summarize it. Two injected HTTP 503 failures precede recovery.'}));
for (const signal of ['SIGTERM','SIGINT']) process.once(signal,async()=>{await app.close();process.exit(0);});
