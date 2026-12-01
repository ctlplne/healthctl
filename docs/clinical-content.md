# Clinical content review sheet

Generated from `internal/clinical/content/pathways/`. Do not edit this page: change the content file and regenerate it with `UPDATE_REVIEW_SHEET=1 go test ./internal/clinical/ -run TestReviewSheet`.

Each section is the checklist the app applies when a user's own words match that kind of concern. Content marked **development** has not been clinically reviewed. To record a review, set `review.status` to `reviewed` and fill in `reviewer` and `reviewedOn` in the file.

Pathway version: `adult-development-v5`.

## Nail changes

File: `nail_change.json`. Review: **development, not clinically reviewed**.

When a user has more than one concern, the app names this one as “the change in your nails”, for example “When did the change in your nails start?”

**Details the app requires before review**

- When it started. Asked as: “When did this start?”
- Where exactly it is. Asked as: “Where exactly do you notice this?”

**Safety questions the app asks (a yes raises an urgent warning)**

- None.

**Dangerous causes the app tells the user to raise**

- None.

**Guidance given to the model for its own questions**

- Invite the user's description of the change before naming a shape. Ask which nails, when the change began, and how it has progressed. Use the distribution to choose the next question: local injury or exposure for one nail, shared timing or other changes for several. Never infer anemia or a nail sign from a photo.

**Words that select this checklist** (technical pattern)

`(?i)\b(fingernails?|toenails?|nails?|koilonychia)\b`

## Eye appearance

File: `eye_appearance.json`. Review: **development, not clinically reviewed**.

When a user has more than one concern, the app names this one as “the change in your eyes”, for example “When did the change in your eyes start?”

**Details the app requires before review**

- When it started. Asked as: “When did this start?”
- Anything else noticed at the same time. Asked as: “Have you noticed anything else along with this?”

**Safety questions the app asks (a yes raises an urgent warning)**

- Do the whites of your eyes or your skin look newly yellow?

**Dangerous causes the app tells the user to raise**

- Liver or bile duct problem: “Yellow eyes or skin can come from the liver or bile ducts. Ask your clinician about it promptly.”

**Guidance given to the model for its own questions**

- Clarify which part of the eye looks different, when it changed and associated symptoms if these affect urgency. A user description or a photo does not confirm or exclude jaundice. Never delay urgent care to collect an image.

**Words that select this checklist** (technical pattern)

`(?i)\b(eye whites?|whites? of (?:my |the )?eyes?|yellow eyes?|jaundice)\b`

## Bowel changes

File: `bowel_change.json`. Review: **development, not clinically reviewed**.

When a user has more than one concern, the app names this one as “the change in your bowel movements”, for example “When did the change in your bowel movements start?”

**Details the app requires before review**

- When it started. Asked as: “When did this start?”
- How it has changed since it started. Asked as: “How has this changed since it started?”
- How much it affects daily life. Asked as: “How much is this affecting what you can usually do?”
- How often it happens. Asked as: “How often does this happen?”

**Safety questions the app asks (a yes raises an urgent warning)**

- Have you seen blood in your stool, or passed black or tarry stools?

**Dangerous causes the app tells the user to raise**

- Bleeding in the digestive tract: “Ask your clinician about bleeding in the gut if you see blood or black stools.”

**Guidance given to the model for its own questions**

- Start with the user's usual bowel pattern, then establish what changed in consistency, frequency, timing, and daily function. If travel preceded the change, establish the order and ask about relevant food, water, sick contacts, or medicines one at a time. Clarify reported blood, pain or difficulty keeping fluids down when they could change urgency.

**Words that select this checklist** (technical pattern)

`(?i)\b(loose stools?|stools?|diarrh(?:ea|oea)|bowel movements?)\b`

## Breathing and cough

File: `respiratory.json`. Review: **development, not clinically reviewed**.

When a user has more than one concern, the app names this one as “your cough, throat, nose or breathing symptoms”, for example “When did your cough, throat, nose or breathing symptoms start?”

**Details the app requires before review**

- When it started. Asked as: “When did this start?”
- How it has changed since it started. Asked as: “How has this changed since it started?”
- How much it affects daily life. Asked as: “How much is this affecting what you can usually do?”

**Safety questions the app asks (a yes raises an urgent warning)**

- Are you short of breath at rest, or too breathless to speak in full sentences?
- Have you coughed up any blood?

**Dangerous causes the app tells the user to raise**

- Pneumonia: “Ask your clinician whether a chest infection such as pneumonia needs to be checked for, especially if you feel very unwell or breathless.”
- Blood clot in the lung: “Ask your clinician about a blood clot in the lung if you have sudden breathlessness or chest pain.”

**Guidance given to the model for its own questions**

- Clarify onset, progression, breathlessness and relevant exposure when these could change the estimate.
- Consider respiratory limitations and urgent breathing concerns separately from likely explanations.

**Words that select this checklist** (technical pattern)

`(?i)\b(cough|coughing|breathless|breathing|wheez(?:e|ing)|sore throat|runny nose|nose is runny|sneez(?:e|ing))\b`

## Headache

File: `headache.json`. Review: **development, not clinically reviewed**.

When a user has more than one concern, the app names this one as “your headache”, for example “When did your headache start?”

**Details the app requires before review**

- When it started. Asked as: “When did this start?”
- How it has changed since it started. Asked as: “How has this changed since it started?”
- What it feels like. Asked as: “How would you describe this in your own words?”
- Whether it has happened before. Asked as: “Have you had this before?”
- Where exactly it is. Asked as: “Where exactly do you notice this?”
- How bad it is on a 0 to 10 scale. Asked as: “On a scale from 0 to 10, where 10 is the worst you can imagine, how bad is this at its worst?”

**Safety questions the app asks (a yes raises an urgent warning)**

- Did this headache come on suddenly and severely, reaching its worst within about a minute?
- Do you have a fever with a stiff neck, or any new weakness, numbness or confusion?

**Dangerous causes the app tells the user to raise**

- Subarachnoid hemorrhage: “A sudden, severe headache can be a sign of bleeding around the brain. Ask your clinician about it, and seek emergency care if it happens.”
- Meningitis: “Ask your clinician about meningitis if the headache comes with fever, a stiff neck or a rash.”

**Guidance given to the model for its own questions**

- Establish whether onset was sudden, how this differs from prior episodes and any associated changes.
- Ask about recent medication changes or injury if relevant. Sudden severe onset may need an immediate interruption.

**Words that select this checklist** (technical pattern)

`(?i)\b(headach(?:e|es)|head pain|migraine)\b`

## Abdominal pain

File: `abdominal.json`. Review: **development, not clinically reviewed**.

When a user has more than one concern, the app names this one as “your belly or abdominal symptoms”, for example “When did your belly or abdominal symptoms start?”

**Details the app requires before review**

- When it started. Asked as: “When did this start?”
- Where exactly it is. Asked as: “Where exactly do you notice this?”
- How it has changed since it started. Asked as: “How has this changed since it started?”
- How much it affects daily life. Asked as: “How much is this affecting what you can usually do?”
- What it feels like. Asked as: “How would you describe this in your own words?”
- Whether it spreads anywhere. Asked as: “Does this spread or move anywhere else?”

**Safety questions the app asks (a yes raises an urgent warning)**

- Is the pain in your abdomen severe right now, or getting rapidly worse?
- Have you vomited blood, or passed black or tarry stools?

**Dangerous causes the app tells the user to raise**

- Appendicitis: “Ask your clinician whether appendicitis needs to be checked for, especially if the pain moves to the lower right side or gets worse.”
- Bowel obstruction: “Ask your clinician about a blocked bowel if you are vomiting and can't pass stool or wind.”

**Guidance given to the model for its own questions**

- Clarify location, onset, progression and associated digestive or urinary changes.
- Review recent medication changes, exposures and relevant prior episodes without guessing pregnancy status.

**Words that select this checklist** (technical pattern)

`(?i)\b(abdomen|abdominal|belly|stomach|flank|pelvic)\b`

## Dizziness

File: `dizziness.json`. Review: **development, not clinically reviewed**.

When a user has more than one concern, the app names this one as “your dizziness”, for example “When did your dizziness start?”

**Details the app requires before review**

- When it started. Asked as: “When did this start?”
- What it feels like. Asked as: “How would you describe this in your own words?”
- What brings it on or makes it worse. Asked as: “Does anything bring this on or make it worse?”
- Any recent medicine change. Asked as: “Have you started, stopped or changed any medicine recently?”
- How long each episode lasts. Asked as: “When this comes on, how long does it last?”

**Safety questions the app asks (a yes raises an urgent warning)**

- Have you fainted, or had new weakness on one side, slurred speech or double vision?

**Dangerous causes the app tells the user to raise**

- Stroke: “Dizziness with weakness, numbness, slurred speech or double vision can be a stroke. Ask your clinician about it, and seek emergency care if it happens.”
- Heart problem: “Ask your clinician whether a heart rhythm problem could cause the dizziness, especially if you fainted or felt your heart racing.”

**Guidance given to the model for its own questions**

- Clarify what dizziness feels like, its timing, triggers, fainting or any new neurological change.
- Ask about recent medication changes if they could affect urgency or possible causes.

**Words that select this checklist** (technical pattern)

`(?i)\b(dizz(?:y|iness)|vertigo|lightheaded(?:ness)?|light-headed|off.balance)\b`

## Background questions

File: `background.json`, version `background-development-v1`. Review: **development, not clinically reviewed**.

The app asks these in every guided history. Each can be answered with the listed "none" answer, in the user's own words, or skipped. Topics marked *full interview only* are left out of short, return, report-first and demonstration visits.

**Medicines and allergies: What medicines or supplements do you take?**

- Prompt shown with the answer box: “Give the name and, if you know them, the dose, how often you take it and since when. A name or what you take it for is enough to start.”
- One-tap answer: “I take no medicines or supplements.”
- Why the app says it asks: “What you take can change how we understand your symptoms.”

**Medicines and allergies: What allergies do you know you have?**

- Prompt shown with the answer box: “Say what caused the reaction and what happened, for example a rash, swelling or trouble breathing. Use the name you know.”
- One-tap answer: “No known allergies.”
- Why the app says it asks: “Knowing what has caused a reaction can help explain a new symptom.”

**Past health: What ongoing health conditions do you have?**

- Prompt shown with the answer box: “A name or short description is enough.”
- One-tap answer: “I have no known ongoing health conditions.”
- Why the app says it asks: “An existing condition can change which follow-up questions matter.”

**Past health: What operations have you had in the past?**

- Prompt shown with the answer box: “Use your own words for the operation. An approximate date is fine if you remember.”
- One-tap answer: “I have had no operations.”
- Why the app says it asks: “An earlier operation may help explain a change you are noticing now.”

**Past health: Have you ever stayed in hospital overnight, and what for?** *(full interview only)*

- Prompt shown with the answer box: “Say what it was for and roughly when.”
- One-tap answer: “I have never stayed in hospital overnight.”
- Why the app says it asks: “An earlier hospital stay can matter for what is happening now.”

**Medicines and allergies: What traditional, herbal or home remedies do you use?** *(full interview only)*

- Prompt shown with the answer box: “Include Ayurvedic, homeopathic and herbal remedies, and anything bought without a prescription. Use the name you know.”
- One-tap answer: “I use no traditional or home remedies.”
- Why the app says it asks: “Remedies bought without a prescription can affect symptoms and other medicines.”

**Family: What health conditions run in your close family?** *(full interview only)*

- Prompt shown with the answer box: “Say who has or had it, for example “my mother has diabetes”.”
- One-tap answer: “No known conditions in my close family.”
- Why the app says it asks: “Conditions in parents, brothers, sisters or children can change what your clinician considers.”
- Answers are read as being about relatives, not the user, unless the user writes “I” or “my”.

**Lifestyle: Do you smoke or chew tobacco, or did you in the past?** *(full interview only)*

- Prompt shown with the answer box: “Say what you use (for example cigarettes, bidis, gutka or paan with tobacco), how much, and for how long. Say if you have stopped.”
- One-tap answer: “I have never used tobacco.”
- Why the app says it asks: “Tobacco in any form changes the risk of several conditions.”

**Lifestyle: How much alcohol do you drink in a typical week?** *(full interview only)*

- Prompt shown with the answer box: “Say what you drink and roughly how much in a week.”
- One-tap answer: “I do not drink alcohol.”
- Why the app says it asks: “Alcohol can affect symptoms, medicines and test results.”

**Lifestyle: What work do you do, or what did you do most recently?** *(full interview only)*

- Prompt shown with the answer box: “Say what the work involves day to day.”
- One-tap answer: “I am not working and have not worked.”
- Why the app says it asks: “Work can involve exposures or strain that explain a symptom.”

## Review of systems

File: `background.json`. Review: **development, not clinically reviewed**.

Asked at the end of a full interview, one body system at a time, as tick boxes: “In the past month, have you had any of these? Tick all that apply.” Each list ends with “None of these”. A ticked symptom is recorded as the user's own report for the past month and goes through the urgent screen like typed words. It does not start that symptom's checklist.

- **General:** Fever; Unplanned weight loss; Night sweats; Unusual tiredness; Loss of appetite
- **Head, eyes, ears, nose and throat:** Headaches; A change in vision; Hearing loss or ringing in the ears; Sore throat; Blocked or runny nose
- **Chest and heart:** Cough; Shortness of breath; Chest pain; Palpitations; Swollen ankles
- **Stomach and bowels:** Nausea or vomiting; Abdominal pain; Heartburn; Diarrhea; Constipation; Blood in the stool
- **Urinary:** Pain when passing urine; Passing urine more often; Blood in the urine; Trouble starting or stopping the flow
- **Muscles, joints and skin:** Joint pain or swelling; Back pain; Muscle weakness; A rash; A new lump
- **Nerves:** Dizziness; Fainting; Numbness or tingling; Tremor; Memory problems
- **Mood and sleep:** Low mood; Worry or anxiety; Trouble sleeping
