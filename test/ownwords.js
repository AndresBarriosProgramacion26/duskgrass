// The box must hand words about rules and lists to the program, and leave other words to what took them before. node test/ownwords.js
const fs = require('fs'), path = require('path');
const page = fs.readFileSync(path.join(__dirname, '..', 'web', 'page.js'), 'utf8');
const from = page.indexOf('const RULES ='), to = page.indexOf('async function loadOwn');
const ownWords = new Function('lists', page.slice(from, to) + 'return ownWords;')(['warranties', 'shops']);
let wrong = 0;
for (const [q, want] of [['every weekday at 9am, open gmail and open slack', true], ['when duskgrass starts open notes', true], ['my rules', true], ['suggest a rule', true], ['my habits', true], ['suggest a film', false], ['remove rule 2', true],
  ['make a list of warranties', true], ['add to warranty: Laptop, ends 1 March 2030', true], ['show warranties', true], ['show my shops', true], ['remove laptop from warranties', true], ['coming up', true],
  ['open gmail', false], ['show warranty card.pdf', false], ['remove Spotify from startup', false], ['add to basket: milk', false], ['every breath you take', false], ['when is the meeting', false]])
  if (ownWords(q) !== want) { wrong++; console.log('WRONG', q, '=>', !want); }
console.log(wrong ? 'OWN WORDS PASSED: False' : 'OWN WORDS PASSED: True'); process.exit(wrong ? 1 : 0);
