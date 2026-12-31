# Custom Tags Example

This example splits a CloudFormation template into files. CloudFormation uses custom YAML tags such as `!Ref`, `!Sub` and `!GetAtt`, and fyaml keeps them.

## Structure

```
with-custom-tags/
  @template.yml
  Outputs/
    BucketArn.yml
  Resources/
    Bucket.yml
```

## Usage

```bash
fyaml examples/with-custom-tags
```

## Expected Output

```yaml
AWSTemplateFormatVersion: "2010-09-09"
Outputs:
  BucketArn:
    Value: !GetAtt Bucket.Arn
Parameters:
  BucketParam:
    Type: String
Resources:
  Bucket:
    Properties:
      BucketName: !Ref BucketParam
      Tags:
        - Key: stack
          Value: !Sub "${AWS::StackName}-bucket"
    Type: AWS::S3::Bucket
```

## JSON Output

JSON has no tags. `fyaml examples/with-custom-tags --format json` drops them, keeps the values, and warns on stderr:

```
[WARN] !GetAtt at Outputs/BucketArn.yml:1:8 was dropped because JSON has no tags
[WARN] !Ref at Resources/Bucket.yml:3:15 was dropped because JSON has no tags
[WARN] !Sub at Resources/Bucket.yml:6:14 was dropped because JSON has no tags
```

`"BucketName": "BucketParam"` no longer refers to the parameter, so use YAML output for templates like this one.
