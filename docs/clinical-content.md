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

## Question wordings

File: `questions.json`. Review: **development, not clinically reviewed**.

The app writes these questions itself. “{topic}” is replaced by “this” or the concern's name, and “{symptom}” by a term from the vocabulary.

- **also_have:** “Have you also noticed {symptom}?” Choices: Yes; No; Not sure. Why the app says it asks: “Whether this is also present can change what might explain your symptoms.”
- **associated:** “Have you noticed anything else along with {topic}?” Why the app says it asks: “Other changes at the same time can change the picture.”
- **character:** “How would you describe {topic} in your own words?” Why the app says it asks: “Your own description often matters more than a label.”
- **concern:** “What worries you most about {topic}?” Why the app says it asks: “Your main worry helps your clinician focus the visit.”
- **course:** “How has {topic} changed since it started?” Choices: Getting better; About the same; Getting worse; It comes and goes. Why the app says it asks: “Whether it is getting better or worse can change what to do next.”
- **duration:** “When {topic} comes on, how long does it last?” Choices: Seconds; Minutes; Hours; It is there all the time. Why the app says it asks: “How long each episode lasts helps tell apart possible causes.”
- **exposure:** “Have you been around anyone with similar symptoms, or travelled recently?” Choices: Yes; No; Not sure. Why the app says it asks: “Contacts and travel can change the likely causes.”
- **frequency:** “How often does {topic} happen?” Choices: It is constant; Several times a day; About once a day; A few times a week; Less often. Why the app says it asks: “How often it happens shows the pattern over time.”
- **intensity:** “On a scale from 0 to 10, where 10 is the worst you can imagine, how bad is {topic} at its worst?” Choices: 0 to 3 (mild); 4 to 6 (moderate); 7 to 10 (severe). Why the app says it asks: “A number makes it easier to compare over time and between visits.”
- **location:** “Where exactly do you notice {topic}?” Why the app says it asks: “The exact place can point toward different causes.”
- **medicine_change:** “Have you started, stopped or changed any medicine recently?” Choices: Yes; No; Not sure. Why the app says it asks: “A recent medicine change can explain new symptoms.”
- **onset:** “When did {topic} start?” Choices: Today; Yesterday; 2 to 7 days ago; More than a week ago. Why the app says it asks: “When it began helps tell apart possible causes.”
- **prior:** “Have you had {topic} before?” Choices: No, this is new; Yes, it's similar; Yes, but this is different. Why the app says it asks: “A first episode and a repeat episode are looked at differently.”
- **radiation:** “Does {topic} spread or move anywhere else?” Choices: No, it stays in one place; Yes, it spreads; Not sure. Why the app says it asks: “Where it spreads can point toward different causes.”
- **relief:** “Does anything make {topic} better?” Why the app says it asks: “What helps can point toward a cause.”
- **severity:** “How much is {topic} affecting what you can usually do?” Choices: I can do my usual activities; Some activities are harder; I have stopped my usual activities. Why the app says it asks: “The effect on daily life helps describe how much it matters.”
- **tried:** “What have you tried for {topic} so far?” Why the app says it asks: “What you have tried, and whether it helped, is useful for your clinician.”
- **triggers:** “Does anything bring {topic} on or make it worse?” Why the app says it asks: “What brings it on helps separate possible causes.”

## Condition list

File: `conditions.json`, version `development-1`. Review: **development, not clinically reviewed**.

A topic whose name is on this list is shown with this name and description. Any other name is labelled as the model's own suggestion.

- **Common cold** (Viral upper respiratory infection): A common viral infection of the nose and throat. Also recognized as: cold; upper respiratory infection; viral uri; urti; viral infection.
- **Nasal allergies** (Allergic rhinitis): Sneezing, a runny or blocked nose and itchy eyes caused by an allergy. Also recognized as: hay fever; seasonal allergies.
- **Influenza**: A viral infection that often comes on quickly with fever, aches and tiredness. Also recognized as: flu.
- **COVID-19**: A viral infection that can affect the nose, throat and lungs. Also recognized as: covid; coronavirus infection; sars-cov-2 infection.
- **Acute bronchitis**: Inflammation of the airways, usually after a cold, with a cough that can last weeks. Also recognized as: chest cold.
- **Pneumonia**: An infection of the lungs that can cause cough, fever and breathlessness. Also recognized as: chest infection; lung infection.
- **Asthma**: A long-term condition in which the airways narrow, causing wheeze, cough or breathlessness. Also recognized as: asthma flare; asthma attack.
- **Sinusitis**: Inflammation of the sinuses that can cause facial pressure and a blocked nose. Also recognized as: sinus infection.
- **Sore throat from a virus** (Viral pharyngitis): A sore throat caused by a viral infection. Also recognized as: pharyngitis; viral sore throat.
- **Strep throat** (Streptococcal pharyngitis): A bacterial throat infection. Also recognized as: streptococcal throat infection.
- **Tension-type headache**: A common headache often felt as pressure or tightness around the head. Also recognized as: tension headache.
- **Migraine**: Recurring headaches that can come with nausea or sensitivity to light. Also recognized as: migraine headache.
- **Medication-overuse headache**: Headaches that come back because pain relief is taken very often. Also recognized as: rebound headache.
- **Subarachnoid hemorrhage**: Bleeding around the brain, which needs emergency care. Also recognized as: brain bleed; subarachnoid haemorrhage.
- **Meningitis**: An infection of the lining around the brain, which needs emergency care. Also recognized as: meningitis infection.
- **Stroke**: Interrupted blood supply to part of the brain, which needs emergency care. Also recognized as: transient ischemic attack; tia; mini-stroke.
- **Inner ear problem** (Vestibular disorder): A problem with the balance organ in the inner ear that can cause spinning dizziness. Also recognized as: benign paroxysmal positional vertigo; bppv; labyrinthitis; vestibular neuritis.
- **Low blood pressure on standing** (Orthostatic hypotension): A drop in blood pressure when standing up that can cause lightheadedness. Also recognized as: postural hypotension.
- **Dehydration**: Not having enough fluid in the body. Also recognized as: fluid loss.
- **Stomach bug** (Viral gastroenteritis): An infection of the gut that causes diarrhea, vomiting or both. Also recognized as: gastroenteritis; stomach flu; gastro.
- **Food poisoning** (Foodborne illness): Illness from contaminated food or drink. Also recognized as: food-borne illness.
- **Irritable bowel syndrome**: A long-term condition that causes stomach pain and changes in bowel habits. Also recognized as: ibs.
- **Acid reflux** (Gastroesophageal reflux disease): Stomach acid coming back up into the food pipe. Also recognized as: gerd; reflux; heartburn.
- **Appendicitis**: Inflammation of the appendix, which may need urgent surgery. Also recognized as: inflamed appendix.
- **Gallstones** (Cholelithiasis): Stones in the gallbladder that can cause pain in the upper right abdomen. Also recognized as: gallbladder attack; biliary colic; cholecystitis.
- **Bowel obstruction** (Intestinal obstruction): A blockage of the bowel, which needs urgent care. Also recognized as: blocked bowel.
- **Bleeding in the digestive tract** (Gastrointestinal bleeding): Bleeding anywhere in the gut, which needs urgent assessment. Also recognized as: gi bleed; gastrointestinal hemorrhage.
- **Bladder infection** (Cystitis): An infection of the bladder that can cause burning and frequent urination. Also recognized as: urinary tract infection; uti.
- **Urinary irritation**: Irritation of the bladder or urethra without a confirmed infection. Also recognized as: bladder irritation.
- **Kidney infection** (Pyelonephritis): An infection of the kidney, which needs prompt treatment. Also recognized as: kidney infection.
- **Liver or bile duct problem** (Hepatobiliary disease): A problem with the liver or bile ducts that can cause yellow skin or eyes. Also recognized as: hepatitis; liver disease; bile duct blockage; jaundice.
- **Iron deficiency** (Iron deficiency anemia): Too little iron in the body, which can cause tiredness and nail changes. Also recognized as: iron deficiency anaemia; anemia; anaemia.
- **Nail injury** (Nail trauma): A change in a nail after an injury. Also recognized as: trauma to the nail; injured nail.
- **Fungal nail infection** (Onychomycosis): A fungal infection that can thicken or discolor nails. Also recognized as: nail fungus.
- **Blood clot in the lung** (Pulmonary embolism): A blood clot in the lungs, which needs emergency care. Also recognized as: pe; pulmonary embolus.
- **Heart problem** (Cardiac cause): A problem with the heart, which can need emergency care. Also recognized as: heart attack; angina; acute coronary syndrome; arrhythmia.

## Symptom vocabulary

File: `vocabulary.json`, version `development-2`. Review: **development, not clinically reviewed**.

The app treats the words on each line as the same finding.

- **Cough** (ICD-10-CM R05): coughing
- **Fever** (ICD-10-CM R50.9): high temperature; a temperature; feverish; pyrexia
- **Shortness of breath** (ICD-10-CM R06.0): breathlessness; breathless; short of breath; difficulty breathing; trouble breathing; breathing difficulty; dyspnea; dyspnoea
- **Wheezing** (ICD-10-CM R06.2): wheeze; wheezy
- **Sneezing** (ICD-10-CM R06.7): sneeze; sneezes
- **Chest pain** (ICD-10-CM R07.4): chest tightness; chest pressure; pain in my chest
- **Sore throat** (ICD-10-CM R07.0): throat pain; painful throat; throat feels sore
- **Runny nose**: nose is runny; rhinorrhea; rhinorrhoea
- **Nasal congestion** (ICD-10-CM R09.81): blocked nose; stuffy nose; congested nose
- **Headache** (ICD-10-CM R51): head pain; headaches
- **Dizziness** (ICD-10-CM R42): dizzy; lightheaded; light-headed; lightheadedness; vertigo
- **Fainting** (ICD-10-CM R55): fainted; faint; passed out; syncope; blacked out
- **Nausea** (ICD-10-CM R11.0): nauseous; queasy; feel sick
- **Vomiting** (ICD-10-CM R11.10): vomited; throwing up; threw up; being sick
- **Diarrhea** (ICD-10-CM R19.7): diarrhoea; loose stools; loose stool; watery stools
- **Constipation** (ICD-10-CM K59.00): constipated
- **Change in bowel habit** (ICD-10-CM R19.4): bowel change; change in bowel movements
- **Abdominal pain** (ICD-10-CM R10.9): stomach pain; belly pain; tummy pain; stomach ache; stomachache; pain in my abdomen; abdominal cramps
- **Blood in stool** (ICD-10-CM K92.1): black stools; tarry stools; black or tarry stools; melena; melaena; rectal bleeding
- **Vomiting blood** (ICD-10-CM K92.0): vomited blood; hematemesis; haematemesis
- **Coughing up blood** (ICD-10-CM R04.2): coughed up blood; hemoptysis; haemoptysis
- **Blood in urine** (ICD-10-CM R31.9): hematuria; haematuria
- **Painful urination** (ICD-10-CM R30.0): pain when peeing; burning when peeing; dysuria; stings when I pee
- **Frequent urination** (ICD-10-CM R35.0): peeing more often; urinating more often
- **Fatigue** (ICD-10-CM R53.83): tiredness; tired; exhausted; exhaustion; worn out
- **Weakness** (ICD-10-CM R53.1): feel weak; feeling weak
- **Rash** (ICD-10-CM R21): skin rash; spots on my skin
- **Itching** (ICD-10-CM L29.9): itchy; itch
- **Swelling** (ICD-10-CM R60.0): swollen; puffy
- **Palpitations** (ICD-10-CM R00.2): heart racing; racing heart; pounding heart; fluttering heart
- **Numbness** (ICD-10-CM R20.0): numb
- **Tingling** (ICD-10-CM R20.2): pins and needles; tingly
- **Confusion** (ICD-10-CM R41.0): confused; disoriented
- **Seizure** (ICD-10-CM R56.9): seizures; convulsion; convulsions
- **Slurred speech** (ICD-10-CM R47.81): slurring my words; speech is slurred; speech was slurred; speech slurred; slurred my words; slurring words; words were slurred; words slurred
- **Facial droop** (ICD-10-CM R29.810): face drooped; face drooping; face droopy; drooping face; droopy face; facial drooping; mouth drooped; mouth drooping; drooping mouth; smile drooped
- **Vision change** (ICD-10-CM H53.9): blurred vision; blurry vision; double vision; loss of vision
- **Tremor** (ICD-10-CM R25.1): shaking hands; shaky hands
- **Joint pain** (ICD-10-CM M25.50): sore joints; painful joints
- **Difficulty swallowing** (ICD-10-CM R13.10): trouble swallowing; hard to swallow; dysphagia
- **Loss of smell** (ICD-10-CM R43.0): can't smell; cannot smell; anosmia
- **Weight loss** (ICD-10-CM R63.4): losing weight; lost weight
- **Loss of appetite** (ICD-10-CM R63.0): not hungry; no appetite; off my food
- **Night sweats** (ICD-10-CM R61): sweating at night
- **Chills** (ICD-10-CM R68.83): shivering; shivers
- **Yellow skin or eyes** (ICD-10-CM R17): jaundice; yellow eyes; yellow skin; eye whites look yellow
- **Insomnia** (ICD-10-CM G47.00): can't sleep; cannot sleep; trouble sleeping
- **Lump** (ICD-10-CM R22.9): a lump; a swelling
- **Suicidal thoughts** (ICD-10-CM R45.851): want to die; kill myself; end my life; thoughts of suicide

## Urgent signs

File: `urgent-signs.json`, policy `development-5`. Review: **development, not clinically reviewed**.

The urgent screen matches these wording patterns in everything the user writes or ticks, then checks negation, timing and who is described. An **emergency** sign interrupts the interview; a **check** sign stays visible and the interview continues. The patterns are technical; each group below needs a clinician to judge what is missing.

**Breathing**

- emergency: `can(?:not|['’]t)\s+(?:breathe|get (?:any |enough )?air(?: in)?|catch (?:my|his|her|their) breath|get (?:my|his|her|their) breath)|could(?:n['’]t| not)\s+(?:breathe|get (?:any )?air|catch (?:my|his|her|their) breath)|can (?:barely|hardly) breathe|(?:unable|not able) to breathe|(?:has|have|had)(?:n['’]t| not) been able to breathe|(?:isn['’]t|is not|wasn['’]t|was not|not) breathing`
- emergency: `struggl(?:e|es|ed|ing) (?:to|for) (?:breathe|breath|air)|(?:hard|difficult) to breathe|(?:hard|rough|terrible|awful) time breathing|(?:trouble|difficulty|problems?) breathing|breathing (?:difficulty|difficulties|problems?)|gasping|short of breath\b[^.;!?]{0,30}\b(?:at rest|resting|sitting(?: still| here| down)?|lying (?:down|flat)|can['’]t (?:finish|speak|talk)|just sitting)|(?:shortness of breath|breathless(?:ness)?) (?:at rest|while resting|lying down|sitting still)|can(?:not|['’]t) (?:speak|talk) in (?:full|whole) sentences|can['’]t finish a sentence`
- emergency: `(?:lips?|fingers?|fingertips) (?:are |is |look |looks |turned |turning |went |have turned |has turned |have gone |has gone |gone |turn |starting to turn |going )?(?:turning |going )?(?:a )?(?:blue|bluish|blueish)|blue lips|(?:turned|gone|went|going) (?:grey|gray|ashen)`
- emergency: `chok(?:e|es|ed|ing)|(?:bad|severe|serious|major) asthma attack|(?:having|had) an asthma attack`

**Chest**

- emergency: `chest (?:pains?|pressure|tightness|discomfort|heaviness)|(?:pain|pains|pressure|tightness|squeezing|heaviness|discomfort|feeling|sensation|weight) in (?:the (?:middle|centre|center) of )?(?:my|his|her|their|the) chest|(?:my|his|her|their) chest (?:hurts|is hurting|is killing me|(?:kind|sort) of hurts|feels (?:tight|heavy|crushed)|is (?:tight|heavy|crushed))|(?:sitting|standing|pressing|pushing|weight) on (?:my|his|her|their) chest|(?:grabbed|clutched|clutching|grabbing) (?:my|his|her|their) chest|heart attacks?`
- emergency: `pain (?:is )?(?:spreading|going|moving|radiating|shooting) (?:to|into|down|up) (?:my|his|her|their) (?:left |right )?(?:arm|jaw|neck|back|shoulder)`

**Stroke and other sudden neurological change**

- emergency: `(?:face|mouth|smile) (?:\w+ ){0,2}(?:drooping|droopy|drooped|sagging|lopsided)|facial droop|drooping face`
- emergency: `(?:speech|words|voice) (?:\w+ ){0,2}slurred|(?:speech|words|voice) (?:sounds?|sounded|is|was|came out|comes out|coming out) (?:\w+ )?(?:weird|strange|funny|wrong|garbled|jumbled|muddled|confused)|slurr(?:ing|ed) (?:(?:my|his|her|their) )?(?:words|speech)|slurred speech`
- emergency: `(?:trouble|difficulty|problems?) (?:speaking|talking|finding (?:my|the) words|getting (?:my|the) words out|understanding words)|can(?:not|['’]t) (?:speak|talk) (?:properly|clearly|right|normally)|can(?:not|['’]t) find (?:my|the) words`
- emergency: `sudden(?:ly)?\b[^.;!?]{0,30}\b(?:weak(?:er|ness)?|numb(?:ness)?|confused|confusion|(?:trouble|difficulty) (?:walking|speaking|talking|seeing)|(?:can(?:not|['’]t)|could(?:n['’]t| not)) (?:walk|speak|talk|see|lift|move|feel|find)|lost (?:the |my )?(?:vision|sight)|blind|double|severe headache|went (?:weak|numb|blind|dark))|(?:weak(?:er|ness)?|numb(?:ness)?|went weak|went numb)\b[^.;!?]{0,30}\b(?:sudden(?:ly)?|all of a sudden)`
- emergency: `(?:one|left|right) side (?:of (?:my|his|her|their) (?:body|face) )?(?:is |feels |went |has gone |has been )?(?:weak|numb|paralys(?:ed|is))|weak(?:ness)? (?:on|down) (?:one|the (?:left|right)|my (?:left|right)) side|numb (?:down |on )?(?:the |my )?(?:whole )?(?:left|right|one) side|(?:half|one side of) (?:my|his|her|their) face (?:is |feels |went )?numb`
- emergency: `(?:left|right|one) (?:hand|arm|leg|foot|side)\b[^.;!?]{0,30}\b(?:(?:gone|went|going|is|are|feels?) )?(?:numb|weak|dead|tingling)|pins and needles (?:down|on|in|all down) (?:my |the |his |her )?(?:whole )?(?:left|right|one) side`
- emergency: `(?:weakness|numbness|drooping) (?:in|of|on) (?:my|his|her|their|one side of (?:my|his|her|their)) (?:face|arm|arms)`
- emergency: `(?:can(?:not|['’]t)|could(?:n['’]t| not)|unable to) (?:lift|move|raise|feel) (?:my|his|her|their) (?:right |left )?(?:arm|arms|leg|legs|hand|hands|face|feet|foot|side)`
- emergency: `(?:lost|lose|losing) (?:the |my |his |her |their |all )?(?:vision|sight)|vision (?:\w+ ){0,2}(?:went|has gone|is going|goes) (?:black|dark|blank|grey|gray)|(?:can(?:not|['’]t)|could(?:n['’]t| not)) see (?:out of|from|with) (?:my|his|her|their|one) (?:left |right )?eye|(?:went|gone|go|going) blind|everything went double|vision loss|loss of vision`
- emergency: `(?:suddenly|very|really|extremely) confused|confused and (?:drowsy|sleepy|can['’]t)|(?:can(?:not|['’]t)|could(?:n['’]t| not)) (?:walk straight|walk properly|keep my balance|stand up straight)|(?:trouble|difficulty) walking|(?:mini[- ]?)?strokes?`
- emergency: `(?:doesn['’]t|does not|didn['’]t|don['’]t|do not) know where (?:he|she|they|i) (?:is|are|am|was)|(?:isn['’]t|wasn['’]t|is not|was not|not) responding|unresponsive|won['’]t wake up|(?:can['’]t|cannot|couldn['’]t) (?:wake (?:him|her|them) up|keep (?:him|her|them|myself) awake|stay awake)|(?:go to sleep|fall asleep|sleep) and never wake up|can['’]t keep (?:my|his|her|their) eyes open|no point (?:in )?(?:living|going on|being alive|being here)`
- emergency: `pass(?:ed|ing|es)? out|(?:lost|lose|losing) consciousness|faint(?:ed|ing|s)?|seeing double|feel(?:ing)? faint|black(?:ed|ing|s)? out|lost consciousness|loss of consciousness|unconscious|collaps(?:e|ed|es|ing)|seizures?|(?:had|having|have) a fit|fitting|convuls(?:ing|ion|ions|ed)|(?:very|extremely) (?:drowsy|sleepy)`

**Headache, neck and rash**

- emergency: `worst headache (?:of (?:my|her|his|their|your) life|(?:i|she|he|they)(?:['’](?:ve|s)| have| has)? ever had)|thunderclap headache|sudden,? (?:severe|intense|explosive|excruciating|bad|terrible|awful|horrible|agonising|agonizing) headache|like (?:i['’]ve|i have|i['’]d|i had) been hit (?:on|in|over) the head|(?:fever|temperature)\b[^.;!?]{0,25}\bstiff neck|stiff neck\b[^.;!?]{0,20}\b(?:fever|temperature)|neck is stiff with (?:a )?(?:fever|temperature)`
- emergency: `rash that (?:doesn['’]t|does not|won['’]t|will not) (?:fade|blanch|go away when)|non-?blanching rash`

**Suicide, self-harm, overdose and poisoning**

- emergency: `(?:kill|killing|hurt|hurting|harm|harming|cut|cutting) (?:myself|himself|herself|themselves)|self[- ]harm(?:ed|ing)?|suicid(?:e|al)|(?:want|wants|wanted|wanting) to (?:die|be dead)|better off dead|end it all|nothing (?:left )?to live for|(?:better off|be better) without me|(?:feel|feels|feeling) like (?:i['’]m|i am) dying|think (?:i['’]m|i am) dying|(?:end|ending|take|taking) (?:my|his|her|their) (?:own )?life|overdos(?:e|ed|es|ing)|took (?:a whole|an entire|all (?:of )?(?:my|the)|most of (?:my|the)|too many) (?:bottle of |pack of |packet of |box of )?(?:\w+ )?(?:pills|tablets|medicines?|meds)|taken too many (?:pills|tablets|medicines?|meds)`
- emergency: `(?:don['’]t|do not|doesn['’]t|does not) want to (?:be alive|live|go on|exist|be here)`
- emergency: `swallowed (?:bleach|poison|cleaning|detergent|antifreeze|a battery|batteries)|drank (?:bleach|poison|antifreeze)|poison(?:ed|ing)`

**Bleeding**

- emergency: `(?:vomit(?:ing|ed|s)?|throw(?:ing|s)? up|threw up|cough(?:ing|ed|s)? up|spit(?:ting|s)? up|spat up) (?:a little |a bit of |some |a lot of |lots of |any )?blood|blood (?:coming up|in (?:my |the )?(?:mouth|phlegm|spit|sputum))|coffee[- ]grounds?|soak(?:ing|ed) through (?:the |my |a )?(?:towels?|pads?|bandages?|dressings?|clothes)|blood in (?:my |his |her |their |the )?(?:vomit|sick)|blood when (?:i|you|he|she|they) coughs?|(?:black|tarry)(?: and tarry)? stools?|stools? (?:are|is|were|was|have been|has been) (?:black|tarry)|bleeding (?:heavily|a lot|badly|profusely)|heavy bleeding|passing (?:a lot of |lots of )?blood`
- emergency: `(?:won['’]t|will not|doesn['’]t|does not|can['’]t|cannot|isn['’]t|is not) stop bleeding|bleeding (?:that )?(?:won['’]t|will not|doesn['’]t|does not|hasn['’]t|has not) stop(?:ped)?|can['’]t stop the bleeding|bleeding won['’]t stop`

**Severe allergic reaction**

- emergency: `(?:throat|airway) (?:is |feels |feels like it['’]s |feels like it is |may be |might be |seems |is starting |started )?(?:closing|swelling shut|tight)|(?:lips|tongue|face|throat|mouth)(?: and (?:lips|tongue|face|throat|mouth))? (?:is |are |has |have )?(?:started |been |starting )?(?:swelling|swollen|swelled)(?: up)?|(?:can(?:not|['’]t)|could(?:n['’]t| not)) swallow|(?:severe|serious|bad) allergic reaction|anaphyla(?:xis|ctic)`

**Abdomen, eye and testicle**

- emergency: `severe (?:abdominal|stomach|belly|tummy) (?:pain|ache)|(?:abdominal|stomach|belly|tummy) pain (?:is )?(?:severe|unbearable|excruciating)|pain in (?:my|the|his|her|their) (?:belly|stomach|abdomen|tummy) is (?:severe|unbearable|excruciating|terrible|awful)|sudden (?:severe )?pain in (?:my|his|her|their) (?:testicle|testicles|scrotum|testis)|severe (?:eye pain|pain in (?:my|his|her|their) eyes?)`

**Lessons from held-out set 2**

- emergency: `chest feels like (?:it['’]s |it is )?(?:in a vi[cs]e|being (?:crushed|squeezed)|on fire|exploding)|(?:pressure|pain|tightness|heaviness) behind (?:my|the|his|her) (?:breastbone|sternum)|tearing (?:pain |feeling )?(?:through|in|across) (?:my|his|her|the) (?:chest|back)`
- emergency: `(?:not|isn['’]t|wasn['’]t) making (?:any )?sense`
- emergency: `can(?:not|['’]t) remember who (?:anyone|people|everyone) (?:is|are)|(?:half|one side of) (?:my|his|her|their) body (?:feels |is |went |has gone )?(?:heavy|weak|numb|dead)|pupils? (?:\w+ ){0,2}(?:bigger|larger|smaller|different sizes?) than|end (?:things|everything)|cut (?:my|his|her|their) wrists?`
- emergency: `took (?:a load|loads|a lot|lots|a handful|handfuls|a bunch) of (?:\w+ )?(?:paracetamol|acetaminophen|tylenol|ibuprofen|pills|tablets|meds|medication|medicine)|(?:poo|poop|bowel movements?) (?:is |are |was |were |has been |have been |looks? )?(?:black|tarry|like tar)|black (?:poo|poop)`
- emergency: `(?:can only|can['’]t|cannot) (?:say|speak|get out) (?:more than )?(?:a few|a couple of|one or two) words|tongue (?:feels |is |looks )?(?:thick|huge|too big)|short of breath (?:right now|now|at the moment)`
- emergency: `(?:headache|head hurts|head pain)\b[^.;!?]{0,20}\blike (?:nothing|never) (?:before|i['’]ve (?:had|felt))|hit (?:my|his|her|their) head\b[^.;!?]{0,40}\b(?:being sick|vomit(?:ing|ed)?|throw(?:ing)? up|threw up|confused|drowsy|passed out)|heart\b[^.;!?]{0,30}\b(?:so|too) fast (?:that )?(?:i|it) (?:can['’]t|cannot) (?:count|keep up)|(?:pregnant|contractions?|labou?r)\b[^.;!?]{0,30}\bbleeding|bleeding\b[^.;!?]{0,30}\b(?:pregnant|contractions?)`
- check: `(?:feel|feeling) (?:so |really |very |a bit )?confused|can['’]t keep (?:anything|any fluids|fluids|water|food) down|burning up|(?:feel|feeling) (?:very|really|extremely) (?:unwell|ill)|shaking uncontrollably|can (?:barely|hardly) stand|heart\b[^.;!?]{0,40}\bfast\b[^.;!?]{0,30}\b(?:dizzy|faint)`
- check: `(?:not|haven['’]t|hasn['’]t|haven't been|hasn't been) (?:been )?(?:peeing|peed|urinating|urinated|passing urine)`

**Needs a prompt check rather than emergency care**

- check: `stop(?:s|ped|ping)? breathing|(?:keep|kept|keeps) falling (?:over|down)|sweating buckets`
- check: `(?:left|right|one) (?:calf|leg) (?:is |has been |became |got )?(?:swollen|swelling)|swollen,? (?:painful |red |tender )?(?:left|right) (?:calf|leg)`
