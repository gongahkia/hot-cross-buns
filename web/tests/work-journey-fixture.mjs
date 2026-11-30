import { writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { pdfFixture } from '../../app-host/tests/pdf-fixture.mjs';
import { fixture } from './fixture.mjs';

export const journeyPrompts = {
  understanding: 'What does the second page of brief.pdf say? Run the document understanding fixture.',
  diagnostics: 'Read the second page of brief.pdf. Run the diagnostic feedback fixture.',
  extraction: 'Quick extraction: Turn alpha.txt into inventory.json with fields entries.',
  text: 'Generate report.txt and companion text files. Run the text files fixture.',
  document: 'Create a DOCX report called handover.docx. Run the document creation fixture.',
  grounded: 'Grounded draft: Read brief.pdf and create handover.docx about page two.',
  pdf: 'Create a PDF report called handover.pdf. Run the PDF creation fixture.',
  workbook: 'Create a spreadsheet called inventory.xlsx. Run the workbook fixture.',
  presentation: 'Create a slide deck called briefing.pptx. Run the presentation fixture.',
  delegation: 'Explain both sources with two independent specialists. Run the delegation fixture.',
  coding: 'Fix greeting.js to return hello. Run the coding fixture.',
  interruption: 'Summarize the note. Run the interruption fixture.',
  dispatch: 'Publish the fixture release update. Run the dispatch fixture.',
};

const answer = content => ({role:'assistant', content});
const call = (id, name, args) => ({
  role:'assistant',
  tool_calls:[{id, type:'function', function:{name, arguments:JSON.stringify(args)}}],
});

export async function workJourneyFixture(options = {}) {
  return fixture({
    inlineWork:true,
    chatCount:1,
    introductionStatus:'skipped',
    async prepareWorkspace(workspace) {
      await Promise.all([
        writeFile(join(workspace,'brief.pdf'),pdfFixture()),
        writeFile(join(workspace,'greeting.js'),'export const greet = () => "hi";\n'),
        writeFile(join(workspace,'alpha.txt'),'ALPHA has 12 entries.\n'),
        writeFile(join(workspace,'beta.txt'),'BETA has 34 entries.\n'),
      ]);
    },
    respond(value, {system}) {
      if (system.includes('Draft the requested evidence brief.')) {
        return answer(JSON.stringify({sections:[{heading:'Page two',sources:[2]}]}));
      }
      if (system.includes('Extract the requested fields from the numbered source.')) {
        return answer(JSON.stringify({entries:{value:12,location:1,quote:'ALPHA has 12 entries.'}}));
      }
      if (!value.tools?.length) return undefined;
      const available = new Set(value.tools.map(tool => tool.function.name));
      const messages = value.messages;
      const anchor = messages.findLastIndex(message => message.role === 'user' &&
        /(?:run the [a-z ]+ fixture|inspect fixture (?:alpha|beta))/i.test(message.content));
      if (anchor < 0) return undefined;
      const task = messages[anchor].content.toLowerCase();
      const results = new Map(messages.slice(anchor + 1).filter(message => message.role === 'tool').map(message => [message.tool_call_id, message.content]));
      const send = (id, name, args) => available.has(name) ? call(id,name,args)
        : available.has('discover_tools') && !results.has('find-'+id) ? call('find-'+id,'discover_tools',{query:name})
          : answer('Fixture could not find required tool '+name);
      const next = (steps, finish) => {
        const step = steps.find(([id]) => !results.has(id));
        return step ? send(...step) : answer(finish());
      };
      if (task.includes('fixture alpha') || task.includes('fixture beta')) {
        const name = task.includes('fixture alpha') ? 'alpha' : 'beta';
        return next([['source','read_file',{path:'source/'+name+'.txt'}]], () => {
          return results.get('source').match(/(?:ALPHA|BETA) has \d+ entries\./)?.[0] || 'Fixture source evidence unavailable';
        });
      }
      if (task.includes('document understanding fixture')) {
        return next([['extract','extract_document',{path:'brief.pdf'}]], () =>
          results.get('extract').includes('Second page') ? 'Page 2 says “Second page”.' : 'Fixture extraction did not contain page 2.');
      }
      if (task.includes('diagnostic feedback fixture')) {
        if (results.has('missing') && !results.has('pdf-range') && !system.includes('A source read failed. Check its exact path and file type')) {
          return answer('Fixture did not receive host diagnostic feedback.');
        }
        return next([
          ['missing','read_file',{path:'source/missing.txt'}],
          ['pdf-range','read_file',{path:'source/brief.pdf',start_line:1,end_line:500}],
        ], () => results.get('pdf-range').includes('Second page') ? 'Read the correct PDF after the failed lookup.' : 'PDF range was unavailable.');
      }
      if (task.includes('text files fixture')) {
        return next([
          ['plain','write_artifact',{path:'report.txt',content:'Ordinary text report.\n'}],
          ['manual','write_artifact',{path:'manual.adoc',content:'= Café guide\n'}],
          ['notes','write_artifact',{path:'NOTES',content:'No extension needed.\n'}],
        ], () => 'Created the three text outputs.');
      }
      if (task.includes('document creation fixture') || task.includes('pdf creation fixture')) {
        const path = task.includes('pdf creation fixture') ? 'handover.pdf' : 'handover.docx';
        return next([['document','work_write_document',{path, document:{
          title:'Handover briefing',
          blocks:[{kind:'heading',level:1,text:'Next steps'},{kind:'paragraph',text:'Review the 46 fixture entries before Friday.'}],
        }}]], () => 'Created '+path+' from the fixture brief.');
      }
      if (task.includes('workbook fixture')) {
        return next([['workbook','work_write_workbook',{path:'inventory.xlsx',workbook:{sheets:[
          {name:'Inventory',columns:[{header:'Group'},{header:'Entries'}],rows:[
            [{value:'Alpha'},{value:12}],[{value:'Beta'},{value:34}],[{value:'Total'},{formula:'SUM(B2:B3)'}],
          ]},
        ]}}]], () => 'Created inventory.xlsx with a total formula.');
      }
      if (task.includes('presentation fixture')) {
        return next([['deck','work_write_presentation',{path:'briefing.pptx',presentation:{
          title:'Inventory briefing',slides:[{title:'Inventory',body:['46 entries in two groups.']}],
        }}]], () => 'Created briefing.pptx with one inventory slide.');
      }
      if (task.includes('delegation fixture')) {
        return next([['delegate','delegate_agents',{tasks:[
          {agent:'source_researcher',task:'Inspect fixture alpha'},
          {agent:'source_researcher',task:'Inspect fixture beta'},
        ]}]], () => {
          const receipt = results.get('delegate');
          return receipt.includes('ALPHA has 12 entries.') && receipt.includes('BETA has 34 entries.')
            ? 'Both specialists verified 12 + 34 = 46 entries.' : 'Fixture specialist results were incomplete.';
        });
      }
      if (task.includes('coding fixture')) {
        return next([
          ['before','code_read_file',{path:'greeting.js'}],
          ['change','code_apply_patch',{patch:'diff --git a/greeting.js b/greeting.js\n--- a/greeting.js\n+++ b/greeting.js\n@@ -1 +1 @@\n-export const greet = () => "hi";\n+export const greet = () => "hello";\n'}],
          ['status','code_git_status',{}],
          ['diff','code_git_diff',{}],
          ['verify','code_run_command',{argv:['git','diff','--check']}],
          ['stage','code_stage',{}],
        ], () => 'Coding fixture review is ready.');
      }
      if (task.includes('interruption fixture')) {
        return next([['read','read_file',{path:'source/note.md'}]], () => 'Inspected the original request.');
      }
      if (task.includes('dispatch fixture') && system.includes('connected')) {
        return next([['send','connector_fixture_publish',{payload:{release:'fixture-only'}}]], () => 'Dispatch fixture answered.');
      }
      return undefined;
    },
    ...options,
  });
}
