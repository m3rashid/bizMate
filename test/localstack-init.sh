#!/bin/sh
# LocalStack SES starts empty: verify the sender so the backend can send mail,
# and keep sent messages available at /_aws/ses for tests to read.
awslocal ses verify-email-identity --email-address no-reply@bizmate.test
