# Release note draft: questionnaires in git (task 11.4)

Draft for the owner to post after the deploy. Replace `<deploy date>` and `<date + 7 days>`.

---

**Quiz answers now live in your repositories**

- **Kata quizzes.** A kata can now ship its own quizzes (manifest format version 2). When you start or
  resume an attempt, `katalog` writes an empty `answers/<quiz>.yaml` for each quiz and commits it. Your agent
  sends the quiz as a questionnaire. You answer it in the browser, and the CLI writes your answers into that file
  and commits it right away. You can also fill in the file in your editor; `katalog status` checks it. Attempts
  are readable by every signed-in user, and so are these answers.
- **Your own journal.** Self-assessments and other questions your agent asks you can go into `journal/` of your
  private workspace (`katalog questionnaire … --journal --topic <topic>`). Your agent reads it later to see how
  you rated yourself on a topic.
- **Katalog keeps fewer copies.** A submitted questionnaire is deleted 7 days after your agent first fetched its
  answers, or 30 days after you submitted it if no agent ever did.

**Questionnaires you answered before `<deploy date>` will be deleted on `<date + 7 days>`.** To keep one, run
this in your workspace folder before then:

```
katalog questionnaire list --status submitted
katalog questionnaire get <id> --journal --topic <topic>
```

This writes the questionnaire and your answers to `journal/` of your workspace and commits them there. Push
the workspace afterwards (`git pull --rebase && git push`), or ask your agent to do it. Update the CLI first
with `katalog update`. Older versions do not have `--journal`, and they cannot read katas in format version 2.

`katalog/go-dejava-zero-values` v1.1.0 is the first kata with quizzes. Attempts at v1.0.0 keep `ANSWERS.md`.
