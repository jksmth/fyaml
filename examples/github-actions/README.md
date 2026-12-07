# GitHub Actions Workflow Example

This example shows how to organize a GitHub Actions workflow by splitting it into separate files for each job.

## Structure

```
github-actions/
├── @workflow.yml      # Workflow metadata (name, triggers)
└── jobs/
    ├── lint.yml       # Linting job
    ├── test.yml       # Test job with matrix
    └── build.yml      # Build job
```

The `@workflow.yml` file merges directly into the root, while the `jobs/` directory becomes a `jobs:` key containing all job definitions.

## Usage

```bash
fyaml examples/github-actions --mode preserve -o .github/workflows/ci.yml
```

This produces a single GitHub Actions workflow file. Using `--mode preserve` keeps the natural order (name, on, jobs) so the `@workflow.yml` merge is visible at the top.

## Why This Helps

Large GitHub Actions workflows can become thousands of lines. By splitting jobs into separate files:

- Each job is easy to find and modify
- Changes are easier to review (one job per file)
- Merge conflicts are reduced
- Job definitions can be reused across workflows

The `@` prefix on `@workflow.yml` tells fyaml to merge its contents directly into the root rather than nesting under a `workflow` key.
